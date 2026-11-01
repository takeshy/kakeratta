import copy
import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location('register', Path(__file__).with_name('register.py'))
register = importlib.util.module_from_spec(spec)
spec.loader.exec_module(register)


def registration():
    return {'additional_apps': {'omaiweb': {
        'account': 'omaiweb-run@example.iam.gserviceaccount.com', 'project': 'example',
        'network_index': 4, 'port': 8105, 'memory': '768m', 'image': 'registry/omaiweb:bootstrap',
        'hosts': ['omaiweb.example.com', '*.shops.example.com'],
        'env': {'PORT': '8080'},
        'secrets': {'SESSION_SECRET': {'project': 'example', 'name': 'session', 'version': '1'}},
    }}}


class RegistrationTests(unittest.TestCase):
    def setUp(self):
        self.runtime = {'identities': {'gemihub': {'account': 'existing', 'project': 'existing'}},
                        'apps': {'gemihub': {'identity': 'gemihub', 'image': 'existing:live', 'port': 8101}}}

    def test_addition_preserves_existing_configuration_and_is_idempotent(self):
        original = copy.deepcopy(self.runtime)
        result = register.merge(self.runtime, registration())
        self.assertEqual(self.runtime, original)
        self.assertEqual(result['apps']['gemihub'], original['apps']['gemihub'])
        self.assertEqual(result['identities']['omaiweb']['network_index'], 4)
        self.assertEqual(result['apps']['omaiweb']['identity'], 'omaiweb')
        result['apps']['omaiweb']['image'] = 'registry/omaiweb:new-release'
        self.assertEqual(register.merge(result, registration())['apps']['omaiweb']['image'], 'registry/omaiweb:new-release')

    def test_rejects_existing_network_and_port_collisions(self):
        self.runtime['identities']['other'] = {'network_index': 4}
        with self.assertRaises(ValueError):
            register.merge(self.runtime, registration())
        del self.runtime['identities']['other']
        self.runtime['apps']['other'] = {'identity': 'other', 'port': 8105}
        with self.assertRaises(ValueError):
            register.merge(self.runtime, registration())

    def test_rejects_unsafe_hosts_reserved_names_and_literal_secrets(self):
        for key, value in [('hosts', ['example.com; return 200;']), ('network_index', 1), ('port', 8088),
                           ('env', {'SESSION_SECRET': 'literal-secret'})]:
            config = registration()
            config['additional_apps']['omaiweb'][key] = value
            with self.subTest(key=key), self.assertRaises(ValueError):
                register.merge(self.runtime, config)
        config = registration()
        config['additional_apps']['gemihub'] = config['additional_apps'].pop('omaiweb')
        with self.assertRaises(ValueError):
            register.merge(self.runtime, config)


if __name__ == '__main__':
    unittest.main()
