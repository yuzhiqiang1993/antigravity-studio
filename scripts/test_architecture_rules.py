"""Exercise the real Gradle architecture gate without editing project sources."""

import pathlib
import subprocess
import tempfile
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[1]


class ArchitectureRulesTest(unittest.TestCase):
    def run_gate(self, configuration, source=None, package="domain.model", dependency_configuration=None, unknown_module=False):
        with tempfile.TemporaryDirectory(prefix="studio-architecture-") as directory:
            root = pathlib.Path(directory)
            if source is not None:
                folder = root / "src/main/kotlin/com/yuzhiqiang/antigravity" / package.replace(".", "/")
                folder.mkdir(parents=True)
                fixture = folder / "Fixture.kt"
                fixture.write_text(source, encoding="utf-8")
                configuration += f'\nsources.setFrom(new File("{fixture.as_posix()}"))\n'
            script = root / "fixture.init.gradle"
            settings = (
                'settingsEvaluated { settings ->\n'
                '  settings.include(":unmapped")\n'
                f'  settings.project(":unmapped").projectDir = new File("{root.as_posix()}")\n'
                '}\n'
            ) if unknown_module else ""
            dependency = (
                f'  rootProject.project(":core:model").dependencies.add("{dependency_configuration}", '
                'rootProject.project(":engine"))\n'
            ) if dependency_configuration else ""
            script.write_text(
                settings + 'gradle.projectsEvaluated {\n' + dependency +
                '  rootProject.project(":core:model").tasks.named("checkModuleArchitecture") {\n'
                + configuration + '\n  }\n}\n',
                encoding="utf-8",
            )
            return subprocess.run(
                [str(ROOT / "gradlew"), ":core:model:checkModuleArchitecture", "--offline",
                 "--no-configuration-cache", "--console=plain", "-I", str(script)],
                cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120,
            )

    def assert_rejected(self, result, diagnostic):
        self.assertNotEqual(0, result.returncode, result.stdout)
        self.assertIn(diagnostic, result.stdout)

    def test_valid_domain_package(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.model\nclass Fixture\n")
        self.assertEqual(0, result.returncode, result.stdout)

    def test_reverse_project_dependency(self):
        result = self.run_gate("", dependency_configuration="implementation")
        self.assert_rejected(result, "Forbidden project dependency: :engine")

    def test_test_dependency_cannot_bypass_layering(self):
        result = self.run_gate("", dependency_configuration="testImplementation")
        self.assert_rejected(result, "Forbidden project dependency: :engine")

    def test_new_module_requires_an_explicit_boundary(self):
        result = self.run_gate("", unknown_module=True)
        self.assert_rejected(result, "Update architectureDependencies")

    def test_forbidden_runtime_import(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.model\nimport java.awt.Desktop\n")
        self.assert_rejected(result, "java.awt.Desktop")

    def test_wrong_module_ownership(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.core.platform\nclass Fixture\n", "core.platform")
        self.assert_rejected(result, "outside this module")

    def test_package_directory_mismatch(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.service\nclass Fixture\n")
        self.assert_rejected(result, "does not match directory")


if __name__ == "__main__":
    unittest.main()
