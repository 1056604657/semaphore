"""Exercise packaging and launch arguments with a recording Docker CLI, no daemon."""
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import unittest


class OfflineTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.src = root / "source tree"
        self.company = self.src / "deployment/company"
        self.company.mkdir(parents=True)
        for name in ("offline.sh", "Dockerfile", "VERSION", "compose.yaml", "run.sh",
                     "ssh.conf", "README.md", "semaphore.env.example", ".gitignore"):
            shutil.copy(Path(__file__).resolve().parent / name, self.company)
        for name in ("LICENSE", "api-docs.yml", "web/package.json", "web/package-lock.json",
                     "go.mod", "go.sum", "pro/go.mod", "pro/go.sum", "api/x", "cli/x", "db/x",
                     "db_lib/x", "pkg/x", "pro_interfaces/x", "services/x", "util/x"):
            path = self.src / name
            path.parent.mkdir(exist_ok=True)
            path.touch()
        self.kit = root / "kit"
        self.release = root / "release"
        self.log = root / "commands"
        docker = root / "docker"
        docker.write_text("""#!/bin/sh
set -eu
echo "$*" >>"$TRACE"
case "$1" in
    version|image) echo "${TEST_PLATFORM:-linux/amd64}" ;;
    context) echo default ;;
    container) exit 1 ;;
    inspect) echo 'running healthy' ;;
    save) test "$2" = -o; echo "$*" >"$3" ;;
    build|tag|run|load) ;;
    *) exit 2 ;;
esac
""")
        docker.chmod(0o700)
        self.env = dict(PATH=str(root) + ":" + os.environ["PATH"], TRACE=str(self.log),
                        HOME=str(root), GIT_CONFIG_NOSYSTEM="1")
        self.cmd("sh", "run.sh", "init")
        self.cmd("git", "init", "-q", str(root))
        self.cmd("git", "add", str(self.src))
        self.cmd("git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                 "commit", "-qm", "fixture")
        self.cmd("sh", "offline.sh", "prepare", self.kit)
        self.log.write_text("")

    def cmd(self, *args, cwd=None, fails=False):
        proc = subprocess.run(args, cwd=cwd or self.company, env=self.env, text=True,
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        self.assertEqual(proc.returncode != 0, fails, proc.stdout)
        return proc.stdout

    def test_build_and_start(self):
        with tarfile.open(self.kit / "source.tar.gz") as archive:
            names = archive.getnames()
            self.assertIn("deployment/company/run.sh", names)
            self.assertFalse(any("secrets/" in n or n.endswith(("semaphore.env", "known_hosts"))
                                 for n in names))
        self.cmd("sh", "offline.sh", "build", self.kit, self.release)
        self.cmd("sha256sum", "-c", "SHA256SUMS", cwd=self.release)
        self.assertNotIn("postgres", (self.release / "semaphore.tar").read_text())
        self.assertFalse((self.release / "compose.yaml").exists())
        self.cmd("sh", "run.sh", "init", cwd=self.release)
        key = self.release / "secrets/access_key_encryption"
        original = key.read_bytes()
        self.cmd("sh", "run.sh", "init", cwd=self.release)
        self.assertEqual(key.read_bytes(), original)
        self.cmd("sh", "run.sh", "start", cwd=self.release, fails=True)
        config = self.release / "semaphore.env"
        config.write_text(config.read_text().replace("HOST=\n", "HOST=rds.example.invalid\n"))
        (self.release / "secrets/db_password").write_text("test-only-$-password")
        self.cmd("sh", "run.sh", "start", cwd=self.release)
        log = self.log.read_text()
        self.assertIn("build --network=none --pull=false", log)
        self.assertIn("OFFLINE=1", log)
        self.assertIn("GOPROXY=off", log)
        self.assertEqual(log.count("run -d --pull=never"), 1)
        self.assertNotIn("test-only-$-password", log)
        self.assertNotIn(original.decode().strip(), log)
        self.assertNotIn("compose ", log)
        self.assertNotIn("pull ", log)

    def test_bad_kit_fails_before_loading(self):
        def reject():
            self.cmd("sh", "offline.sh", "build", self.kit, self.release, fails=True)
            self.assertNotIn("load -i", self.log.read_text())
            self.assertFalse(self.release.exists())

        self.env["TEST_PLATFORM"] = "linux/arm64"
        reject()
        self.env.pop("TEST_PLATFORM")
        (self.src / "go.sum").write_text("changed")
        reject()
        (self.src / "go.sum").write_text("")
        (self.kit / "dependencies.tar").write_text("damaged")
        reject()


if __name__ == "__main__":
    unittest.main()
