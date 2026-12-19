#!/usr/bin/env python3
import argparse
import json
import os
import secrets
import shlex
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path


class APIError(RuntimeError):
    def __init__(self, message, statusCode=0):
        super().__init__(message)
        self.statusCode = statusCode


def loadDotEnv(path):
    file = Path(path)
    if not file.exists():
        return
    for line in file.read_text().splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        key = key.strip()
        value = value.strip().strip("\"'")
        if key:
            os.environ.setdefault(key, value)


class APIClient:
    def __init__(self, baseURL, token):
        self.baseURL = baseURL.rstrip("/")
        self.token = token

    def request(self, method, path, payload=None, attempts=3, sleep=time.sleep):
        headers = {"Accept": "application/json"}
        if self.token:
            headers["x-api-key"] = self.token
        data = None
        if payload is not None:
            data = json.dumps(payload).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(self.baseURL+path, data=data, headers=headers, method=method)
        for attempt in range(attempts):
            try:
                with urllib.request.urlopen(req, timeout=30) as response:
                    body = response.read()
                    return json.loads(body) if body else {}
            except urllib.error.HTTPError as err:
                error = APIError(f"{method} {path}: HTTP {err.code}", err.code)
                retryable = err.code in {429, 500, 502, 503, 504}
                cause = err
            except urllib.error.URLError as err:
                error = APIError(f"{method} {path}: {err.reason}")
                retryable = True
                cause = err
            if method not in {"GET", "DELETE"} or not retryable or attempt+1 == attempts:
                raise error from cause
            sleep(2**attempt)


class AezaClient(APIClient):
    def sshKeys(self):
        return self.request("GET", "/services/ssh-keys").get("items", [])

    def findSSHKey(self, name):
        for key in self.sshKeys():
            if key.get("name") == name:
                return int(key["id"])
        return 0

    def createSSHKey(self, name, publicKey, attempts=3, sleep=time.sleep):
        for attempt in range(attempts):
            try:
                result = self.request("POST", "/services/ssh-keys", {"name": name, "publicKey": publicKey, "autoAssign": False})
                return int(result["id"])
            except APIError as err:
                if err.statusCode not in {0, 429, 500, 502, 503, 504} or attempt+1 == attempts:
                    raise
                sleep(2**attempt)
                keyID = self.findSSHKey(name)
                if keyID:
                    return keyID

    def deleteSSHKeysByName(self, name):
        for key in self.sshKeys():
            if key.get("name") == name:
                self.deleteSSHKey(int(key["id"]))

    def createOrder(self, productID, name, osSlug, keyID):
        return self.request("POST", "/services/orders", {
            "method": "balance",
            "orders": [{
                "productId": productID,
                "name": name,
                "count": 1,
                "term": "hour",
                "termCount": 1,
                "autoProlong": False,
                "parameters": {"os": osSlug},
                "sshKeyIds": [keyID],
            }],
        })

    def transaction(self, transactionID):
        return self.request("GET", f"/billing/transactions/{transactionID}")

    def service(self, serviceID):
        return self.request("GET", f"/services/{serviceID}")

    def services(self):
        return self.request("GET", "/services").get("items", [])

    def deleteService(self, serviceID):
        try:
            return self.request("DELETE", f"/services/{serviceID}")
        except APIError as err:
            if err.statusCode == 404:
                return {}
            raise

    def deleteSSHKey(self, keyID):
        try:
            return self.request("DELETE", f"/services/ssh-keys/{keyID}")
        except APIError as err:
            if err.statusCode == 404:
                return {}
            raise

    def deleteByName(self, name):
        for service in self.services():
            if service.get("name") == name:
                self.deleteService(int(service["id"]))


class GitHubClient(APIClient):
    def request(self, method, path, payload=None):
        headers = {"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
        if self.token:
            headers["Authorization"] = "Bearer "+self.token
        data = None
        if payload is not None:
            data = json.dumps(payload).encode()
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(self.baseURL+path, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=30) as response:
                body = response.read()
                return json.loads(body) if body else {}
        except urllib.error.HTTPError as err:
            raise APIError(f"{method} {path}: HTTP {err.code}", err.code) from err
        except urllib.error.URLError as err:
            raise APIError(f"{method} {path}: {err.reason}") from err

    def registrationToken(self, repository):
        result = self.request("POST", f"/repos/{repository}/actions/runners/registration-token")
        return result["token"]

    def runners(self, repository):
        return self.request("GET", f"/repos/{repository}/actions/runners?per_page=100").get("runners", [])

    def waitOnline(self, repository, name, attempts=60, sleep=time.sleep):
        for _ in range(attempts):
            for runner in self.runners(repository):
                if runner.get("name") == name and runner.get("status") == "online":
                    return
            sleep(2)
        raise APIError("runner did not become online")

    def deregister(self, repository, name):
        for runner in self.runners(repository):
            if runner.get("name") == name:
                self.request("DELETE", f"/repos/{repository}/actions/runners/{runner['id']}")


def emit(name, value):
    print(f"{name}={value}")
    output = os.environ.get("GITHUB_OUTPUT")
    if output:
        with open(output, "a", encoding="utf-8") as file:
            file.write(f"{name}={value}\n")


def runCommand(args, stdin=None, env=None):
    subprocess.run(args, check=True, stdin=stdin, env=env)


def waitTransaction(client, transactionID, attempts=120, sleep=time.sleep):
    for _ in range(attempts):
        tx = client.transaction(transactionID)
        if tx.get("status") == "cancelled":
            raise APIError("order transaction was cancelled")
        if tx.get("status") == "performed" and int(tx.get("serviceId", 0)) > 0:
            return int(tx["serviceId"])
        sleep(5)
    raise APIError("order transaction did not complete")


def waitService(client, serviceID, attempts=120, sleep=time.sleep):
    for _ in range(attempts):
        service = client.service(serviceID)
        if service.get("status") == "active" and service.get("ip"):
            return service["ip"]
        if service.get("status") in {"error", "failed", "cancelled"}:
            raise APIError(f"service entered {service['status']}")
        sleep(5)
    raise APIError("service did not become active")


def createRunner(aeza, github, productID, osSlug, repository, setupScript, run=runCommand, sleep=time.sleep):
    name = "valigo-bench-"+secrets.token_hex(6)
    keyID = 0
    serviceID = 0
    with tempfile.TemporaryDirectory(prefix="aeza-runner-") as work:
        privateKey = Path(work)/"id_ed25519"
        run(["ssh-keygen", "-q", "-t", "ed25519", "-f", str(privateKey), "-N", "", "-C", name])
        publicKey = Path(str(privateKey)+".pub").read_text().strip()
        try:
            keyID = aeza.createSSHKey(name, publicKey)
            emit("ssh_key_id", keyID)
            order = aeza.createOrder(productID, name, osSlug, keyID)
            transactions = order.get("transactions", [])
            if not transactions:
                raise APIError("order returned no transactions")
            for item in transactions:
                serviceID = waitTransaction(aeza, int(item["id"]), sleep=sleep)
                break
            emit("service_id", serviceID)
            ip = waitService(aeza, serviceID, sleep=sleep)
            token = github.registrationToken(repository)
            setupPath = Path(work)/"setup.sh"
            setupPath.write_bytes((
                f"export GITHUB_REPOSITORY={shlex.quote(repository)}\n"
                f"export RUNNER_NAME={shlex.quote(name)}\n"
                f"export RUNNER_REGISTRATION_TOKEN={shlex.quote(token)}\n"
            ).encode() + Path(setupScript).read_bytes())
            with open(setupPath, "rb") as setup:
                run(["ssh", "-i", str(privateKey), "-o", "StrictHostKeyChecking=accept-new", "-o", "ConnectTimeout=15", "root@"+ip, "bash", "-s"], stdin=setup)
            github.waitOnline(repository, name, sleep=sleep)
            emit("label", name)
            emit("ip", ip)
            return {"name": name, "service_id": serviceID, "ssh_key_id": keyID, "ip": ip}
        except Exception:
            cleanupFailed = False
            try:
                if serviceID:
                    aeza.deleteService(serviceID)
                else:
                    aeza.deleteByName(name)
            except APIError:
                cleanupFailed = True
            try:
                if keyID:
                    aeza.deleteSSHKey(keyID)
                else:
                    aeza.deleteSSHKeysByName(name)
            except APIError:
                cleanupFailed = True
            if not cleanupFailed:
                emit("resources_removed", True)
            raise


def deleteRunner(aeza, github, repository, serviceID, keyID, name):
    deregisterErr = None
    if name:
        try:
            github.deregister(repository, name)
        except APIError as err:
            deregisterErr = err
    if serviceID:
        aeza.deleteService(serviceID)
    if keyID:
        aeza.deleteSSHKey(keyID)
    if deregisterErr:
        raise deregisterErr


def products(client):
    for product in client.request("GET", "/services/products?type=vps").get("items", []):
        print(json.dumps({"id": product.get("id"), "name": product.get("name"), "group": product.get("group", {}).get("name"), "parameters": product.get("parameters"), "available": product.get("isAvailable")}))


def main():
    parser = argparse.ArgumentParser(description="Manage ephemeral AEZA GitHub Actions runners")
    parser.add_argument("command", choices=["create", "delete", "products"])
    parser.add_argument("--setup", default="scripts/aeza-runner-setup.sh")
    args = parser.parse_args()
    loadDotEnv(".env")
    aeza = AezaClient(os.environ.get("AEZA_API_URL", "https://my.aeza.net/api/v2"), os.environ.get("AEZA_API_KEY", ""))
    github = GitHubClient("https://api.github.com", os.environ.get("RUNNER_GITHUB_TOKEN", ""))
    repository = os.environ.get("GITHUB_REPOSITORY", "Insei/valigo")
    if args.command == "products":
        products(aeza)
        return
    if args.command == "create":
        if not os.environ.get("AEZA_API_KEY") or not os.environ.get("RUNNER_GITHUB_TOKEN"):
            raise SystemExit("AEZA_API_KEY and RUNNER_GITHUB_TOKEN are required")
        productID = int(os.environ.get("AEZA_PRODUCT_ID", "150"))
        if productID == 0:
            raise SystemExit("AEZA_PRODUCT_ID is required; use the products command to choose it")
        createRunner(aeza, github, productID, os.environ.get("AEZA_OS", "debian_12"), repository, args.setup)
        return
    deleteRunner(aeza, github, repository, int(os.environ.get("AEZA_SERVICE_ID", "0")), int(os.environ.get("AEZA_SSH_KEY_ID", "0")), os.environ.get("RUNNER_NAME", ""))


if __name__ == "__main__":
    main()
