import hashlib
import json
import subprocess
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
from test_register import registration


class BundleTests(unittest.TestCase):
    def test_archive_and_persisted_variables_preserve_original_configuration(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source, output, variables = root / 'registration.json', root / 'bundle.tar.gz', root / 'terraform.tfvars'
            data = registration()
            data['additional_build_accounts'] = ['omaiweb-build@example.com']
            data['additional_apps']['omaiweb']['env']['LITERAL'] = '${preserve-this}'
            source.write_text(json.dumps(data))
            variables.write_text('bundle_object = "original/bootstrap.tar.gz"\n')
            script = Path(__file__).with_name('prepare-bundle.py')
            args = [sys.executable, str(script), '--registration', str(source), '--output', str(output), '--tfvars', str(variables)]
            for _ in range(2):
                result = subprocess.check_output(args, text=True).strip()
                self.assertEqual(result, 'extensions/' + hashlib.sha256(output.read_bytes()).hexdigest() + '.tar.gz')
                with tarfile.open(output) as archive:
                    self.assertEqual(json.load(archive.extractfile('additional-apps.json')), data)
                    self.assertTrue(all(item.isfile() for item in archive.getmembers()))
                    self.assertNotIn('runtime.json', archive.getnames())
                text = variables.read_text()
                self.assertTrue(text.startswith('bundle_object = "original/bootstrap.tar.gz"'))
                self.assertEqual(text.count('# BEGIN additional apps'), 1)
                self.assertIn('$${preserve-this}', text)
                self.assertIn(result, text)
                self.assertEqual(variables.stat().st_mode & 0o777, 0o600)


if __name__ == '__main__':
    unittest.main()
