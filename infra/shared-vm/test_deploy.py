import importlib.util
import unittest
from pathlib import Path
from unittest.mock import patch
from types import SimpleNamespace

spec = importlib.util.spec_from_file_location('deploy', Path(__file__).with_name('deploy.py'))
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)


class ContainerTests(unittest.TestCase):
    def test_additional_runtime_uses_its_own_metadata_gateway_and_port(self):
        app = {'identity': 'omaiweb', 'network_index': 4, 'account': 'omaiweb@example.com',
               'env': {'PORT': '8080'}, 'secrets': {'SESSION_SECRET': {'project': 'example', 'name': 'session', 'version': '1'}},
               'port': 8105, 'memory': '768m', 'image': 'registry/omaiweb:version'}
        with patch.object(deploy.subprocess, 'run', return_value=SimpleNamespace(returncode=1)), \
                patch.object(deploy, 'fetch_secret', return_value='secret\nwith-newline'), \
                patch.object(deploy, 'command') as run:
            deploy.run_container('omaiweb', app)
        args, kwargs = run.call_args
        self.assertIn('shared-omaiweb', args)
        self.assertIn('127.0.0.1:8105:8080', args)
        self.assertNotIn('secret\nwith-newline', args)
        self.assertEqual(kwargs['env']['GCE_METADATA_HOST'], '172.28.4.1:8088')
        self.assertEqual(kwargs['env']['GCE_METADATA_IP'], '172.28.4.1:8088')
        self.assertEqual(kwargs['env']['SESSION_SECRET'], 'secret\nwith-newline')


if __name__ == '__main__':
    unittest.main()
