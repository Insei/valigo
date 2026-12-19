import contextlib
import importlib.util
import io
import json
import os
import tempfile
import unittest
import urllib.error
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("aeza_runner", ROOT/"scripts/aeza_runner.py")
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)


class FakeAeza:
    def __init__(self):
        self.calls = []
        self.orderError = False
        self.keyError = False
        self.transactionStatus = "performed"
        self.serviceStatus = "active"

    def createSSHKey(self, name, publicKey):
        self.calls.append(("key", name, publicKey))
        if self.keyError:
            raise runner.APIError("key request timed out", 504)
        return 42

    def sshKeys(self):
        return [{"id": 42, "name": self.calls[0][1]}] if self.calls else []

    def deleteSSHKeysByName(self, name):
        for key in self.sshKeys():
            if key["name"] == name:
                self.deleteSSHKey(key["id"])

    def createOrder(self, productID, name, osSlug, keyID):
        self.calls.append(("order", productID, name, osSlug, keyID))
        if self.orderError:
            raise runner.APIError("order failed")
        return {"transactions": [{"id": 7}]}

    def transaction(self, transactionID):
        return {"status": self.transactionStatus, "serviceId": 99}

    def service(self, serviceID):
        return {"status": self.serviceStatus, "ip": "192.0.2.1"}

    def services(self):
        return [{"id": 99, "name": self.calls[1][2]}] if len(self.calls) > 1 else []

    def deleteService(self, serviceID):
        self.calls.append(("delete-service", serviceID))

    def deleteSSHKey(self, keyID):
        self.calls.append(("delete-key", keyID))

    def deleteByName(self, name):
        self.calls.append(("delete-name", name))
        self.deleteService(99)


class FakeGitHub:
    def __init__(self, deregisterError=False):
        self.deregisterError = deregisterError
        self.deregistered = False

    def registrationToken(self, repository):
        return "registration-token"

    def waitOnline(self, repository, name, sleep):
        self.online = name

    def deregister(self, repository, name):
        if self.deregisterError:
            raise runner.APIError("failed")
        self.deregistered = True


class RunnerTests(unittest.TestCase):
    def fakeRun(self, args, stdin=None, env=None):
        if args[0] == "ssh-keygen":
            private = Path(args[args.index("-f")+1])
            private.write_text("private")
            Path(str(private)+".pub").write_text("public key")
            return
        self.sshArgs = args
        self.assertGreaterEqual(stdin.fileno(), 0)
        self.setup = stdin.read()

    def create(self, aeza=None, github=None):
        aeza = aeza or FakeAeza()
        github = github or FakeGitHub()
        with tempfile.TemporaryDirectory() as work:
            setup = Path(work)/"setup.sh"
            setup.write_text("echo ready\n")
            with contextlib.redirect_stdout(io.StringIO()):
                result = runner.createRunner(aeza, github, 5, "debian_12", "Insei/valigo", setup, run=self.fakeRun, sleep=lambda _: None)
        return aeza, github, result

    def testCreate(self):
        aeza, github, result = self.create()
        self.assertEqual(99, result["service_id"])
        self.assertEqual(42, result["ssh_key_id"])
        order = next(call for call in aeza.calls if call[0] == "order")
        self.assertEqual(42, order[4])
        self.assertEqual("public key", aeza.calls[0][2])
        self.assertEqual(result["name"], github.online)
        self.assertIn(b"RUNNER_REGISTRATION_TOKEN=registration-token", self.setup)
        self.assertNotIn("registration-token", self.sshArgs)
        self.assertTrue(self.setup.endswith(b"echo ready\n"))

    def testOrderFailureCleansKey(self):
        aeza = FakeAeza()
        aeza.orderError = True
        with self.assertRaises(runner.APIError):
            self.create(aeza)
        self.assertIn(("delete-key", 42), aeza.calls)
        self.assertTrue(any(call[0] == "delete-name" for call in aeza.calls))

    def testKeyCreationFailureCleansOrphan(self):
        aeza = FakeAeza()
        aeza.keyError = True
        with self.assertRaises(runner.APIError):
            self.create(aeza)
        self.assertIn(("delete-key", 42), aeza.calls)

    def testSetupFailureCleansService(self):
        aeza = FakeAeza()
        self.fakeRun = lambda args, stdin=None, env=None: (_ for _ in ()).throw(runner.APIError("ssh failed")) if args[0] == "ssh" else RunnerTests.fakeRun(self, args, stdin, env)
        with self.assertRaises(runner.APIError):
            self.create(aeza)
        self.assertIn(("delete-service", 99), aeza.calls)
        self.assertIn(("delete-key", 42), aeza.calls)

    def testNoTransactions(self):
        aeza = FakeAeza()
        aeza.createOrder = lambda *args: {"transactions": []}
        with self.assertRaises(runner.APIError):
            self.create(aeza)
        self.assertIn(("delete-key", 42), aeza.calls)

    def testWaitTransaction(self):
        aeza = FakeAeza()
        aeza.transactionStatus = "cancelled"
        with self.assertRaises(runner.APIError):
            runner.waitTransaction(aeza, 7, attempts=1, sleep=lambda _: None)
        aeza.transactionStatus = "created"
        with self.assertRaises(runner.APIError):
            runner.waitTransaction(aeza, 7, attempts=1, sleep=lambda _: None)

    def testWaitService(self):
        aeza = FakeAeza()
        aeza.serviceStatus = "error"
        with self.assertRaises(runner.APIError):
            runner.waitService(aeza, 99, attempts=1, sleep=lambda _: None)
        aeza.serviceStatus = "activation_wait"
        with self.assertRaises(runner.APIError):
            runner.waitService(aeza, 99, attempts=1, sleep=lambda _: None)

    def testDelete(self):
        aeza, github = FakeAeza(), FakeGitHub()
        runner.deleteRunner(aeza, github, "Insei/valigo", 99, 42, "runner")
        self.assertTrue(github.deregistered)
        self.assertIn(("delete-service", 99), aeza.calls)
        self.assertIn(("delete-key", 42), aeza.calls)

    def testDeleteStillCleansAfterGitHubError(self):
        aeza, github = FakeAeza(), FakeGitHub(deregisterError=True)
        with self.assertRaises(runner.APIError):
            runner.deleteRunner(aeza, github, "Insei/valigo", 99, 42, "runner")
        self.assertIn(("delete-service", 99), aeza.calls)
        self.assertIn(("delete-key", 42), aeza.calls)

    def testDeletesAreIdempotent(self):
        aeza = runner.AezaClient("https://example.test", "")
        aeza.request = mock.Mock(side_effect=runner.APIError("missing", 404))
        aeza.deleteService(99)
        aeza.deleteSSHKey(42)
        aeza.request = mock.Mock(side_effect=runner.APIError("denied", 403))
        with self.assertRaises(runner.APIError):
            aeza.deleteService(99)
        with self.assertRaises(runner.APIError):
            aeza.deleteSSHKey(42)

    def testDotEnv(self):
        with tempfile.TemporaryDirectory() as work:
            file = Path(work)/".env"
            file.write_text("AEZA_TEST_ONE=value\n# comment\ninvalid\nAEZA_TEST_TWO=\"two\"\n")
            with mock.patch.dict(os.environ, {"AEZA_TEST_ONE": "existing"}, clear=False):
                os.environ.pop("AEZA_TEST_TWO", None)
                runner.loadDotEnv(file)
                self.assertEqual("existing", os.environ["AEZA_TEST_ONE"])
                self.assertEqual("two", os.environ["AEZA_TEST_TWO"])
            runner.loadDotEnv(Path(work)/"missing")

    def testEmit(self):
        with tempfile.TemporaryDirectory() as work:
            output = Path(work)/"output"
            with mock.patch.dict(os.environ, {"GITHUB_OUTPUT": str(output)}):
                with contextlib.redirect_stdout(io.StringIO()):
                    runner.emit("service_id", 99)
            self.assertEqual("service_id=99\n", output.read_text())

    def testRunCommand(self):
        runner.runCommand(["/bin/true"])

    def testSetupUsesFullReleaseAssetNames(self):
        script = (ROOT/"scripts/aeza-runner-setup.sh").read_text()
        self.assertIn('installLatest cli/cli gh_ "_linux_amd64"', script)
        self.assertIn('installLatest actions/runner actions-runner-linux-x64- ""', script)

    def testProducts(self):
        client = runner.AezaClient("https://example.test", "")
        client.request = mock.Mock(return_value={"items": [{"id": 1, "name": "plan", "isAvailable": True}]})
        with contextlib.redirect_stdout(io.StringIO()) as output:
            runner.products(client)
        self.assertEqual("plan", json.loads(output.getvalue())["name"])


class APITests(unittest.TestCase):
    def testRequest(self):
        response = mock.Mock()
        response.read.return_value = b'{"ok":true}'
        response.__enter__ = mock.Mock(return_value=response)
        response.__exit__ = mock.Mock(return_value=False)
        with mock.patch("urllib.request.urlopen", return_value=response):
            client = runner.APIClient("https://example.test/", "token")
            self.assertEqual({"ok": True}, client.request("POST", "/path", {"x": 1}))

    def testRequestEmpty(self):
        response = mock.Mock()
        response.read.return_value = b""
        response.__enter__ = mock.Mock(return_value=response)
        response.__exit__ = mock.Mock(return_value=False)
        with mock.patch("urllib.request.urlopen", return_value=response):
            self.assertEqual({}, runner.APIClient("https://example.test", "").request("GET", "/"))

    def testRequestRetriesTemporaryFailures(self):
        response = mock.Mock()
        response.read.return_value = b'{"ok":true}'
        response.__enter__ = mock.Mock(return_value=response)
        response.__exit__ = mock.Mock(return_value=False)
        err = urllib.error.HTTPError("url", 504, "failed", {}, io.BytesIO(b""))
        sleep = mock.Mock()
        with mock.patch("urllib.request.urlopen", side_effect=[err, response]) as request:
            client = runner.APIClient("https://example.test", "")
            self.assertEqual({"ok": True}, client.request("GET", "/", sleep=sleep))
        self.assertEqual(2, request.call_count)
        sleep.assert_called_once_with(1)

    def testRequestRetriesNetworkErrors(self):
        response = mock.Mock()
        response.read.return_value = b""
        response.__enter__ = mock.Mock(return_value=response)
        response.__exit__ = mock.Mock(return_value=False)
        with mock.patch("urllib.request.urlopen", side_effect=[urllib.error.URLError("offline"), response]) as request:
            self.assertEqual({}, runner.APIClient("https://example.test", "").request("GET", "/", sleep=lambda _: None))
        self.assertEqual(2, request.call_count)

    def testRequestDoesNotRetryPosts(self):
        err = urllib.error.HTTPError("url", 504, "failed", {}, io.BytesIO(b""))
        with mock.patch("urllib.request.urlopen", side_effect=err) as request:
            with self.assertRaises(runner.APIError):
                runner.APIClient("https://example.test", "").request("POST", "/", sleep=lambda _: None)
        self.assertEqual(1, request.call_count)

    def testHTTPError(self):
        err = urllib.error.HTTPError("url", 400, "failed", {}, io.BytesIO(b""))
        with mock.patch("urllib.request.urlopen", side_effect=err):
            with self.assertRaises(runner.APIError):
                runner.APIClient("https://example.test", "").request("GET", "/")

    def testURLError(self):
        with mock.patch("urllib.request.urlopen", side_effect=urllib.error.URLError("offline")):
            with self.assertRaises(runner.APIError):
                runner.APIClient("https://example.test", "").request("GET", "/", attempts=1)

    def testSSHKeyRecoveryAfterTimeout(self):
        client = runner.AezaClient("https://example.test", "")
        client.request = mock.Mock(side_effect=[
            runner.APIError("timeout", 504),
            {"items": [{"id": 42, "name": "runner"}]},
        ])
        sleep = mock.Mock()
        self.assertEqual(42, client.createSSHKey("runner", "public", sleep=sleep))
        self.assertEqual(2, client.request.call_count)
        sleep.assert_called_once_with(1)

    def testSSHKeyRetriesWhenNotCreated(self):
        client = runner.AezaClient("https://example.test", "")
        client.request = mock.Mock(side_effect=[
            runner.APIError("timeout", 504),
            {"items": []},
            {"id": 42},
        ])
        self.assertEqual(42, client.createSSHKey("runner", "public", sleep=lambda _: None))
        self.assertEqual(3, client.request.call_count)

    def testSSHKeyRejectsPermanentFailure(self):
        client = runner.AezaClient("https://example.test", "")
        client.request = mock.Mock(side_effect=runner.APIError("denied", 403))
        with self.assertRaises(runner.APIError):
            client.createSSHKey("runner", "public", sleep=lambda _: None)
        self.assertEqual(1, client.request.call_count)

    def testSSHKeyRetriesAreBounded(self):
        client = runner.AezaClient("https://example.test", "")
        client.request = mock.Mock(side_effect=[
            runner.APIError("timeout", 504),
            {"items": []},
            runner.APIError("timeout", 504),
        ])
        with self.assertRaises(runner.APIError):
            client.createSSHKey("runner", "public", attempts=2, sleep=lambda _: None)
        self.assertEqual(3, client.request.call_count)

    def testDeleteSSHKeysByName(self):
        client = runner.AezaClient("https://example.test", "")
        client.request = mock.Mock(return_value={"items": [{"id": 42, "name": "runner"}, {"id": 43, "name": "other"}]})
        client.deleteSSHKey = mock.Mock()
        client.deleteSSHKeysByName("runner")
        client.deleteSSHKey.assert_called_once_with(42)
        client.request.return_value = {"items": []}
        self.assertEqual(0, client.findSSHKey("runner"))

    def testGitHubRequests(self):
        github = runner.GitHubClient("https://example.test", "token")
        github.request = mock.Mock(return_value={"token": "registration"})
        self.assertEqual("registration", github.registrationToken("Insei/valigo"))
        github.request = mock.Mock(return_value={"runners": [{"name": "runner", "status": "online", "id": 1}]})
        github.waitOnline("Insei/valigo", "runner", sleep=lambda _: None)
        github.deregister("Insei/valigo", "runner")
        github.waitOnline("Insei/valigo", "runner", sleep=lambda _: None)

    def testGitHubWaitTimeout(self):
        github = runner.GitHubClient("https://example.test", "")
        github.request = mock.Mock(return_value={"runners": []})
        with self.assertRaises(runner.APIError):
            github.waitOnline("Insei/valigo", "missing", attempts=1, sleep=lambda _: None)


if __name__ == "__main__":
    unittest.main()
