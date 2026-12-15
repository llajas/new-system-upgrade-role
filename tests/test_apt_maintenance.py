import os
import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]

class AptMaintenanceTest(unittest.TestCase):
    def test_existing_trixie_is_repaired_idempotently(self):
        with tempfile.TemporaryDirectory() as d:
            apt = pathlib.Path(d)
            (apt / 'apt.conf.d').mkdir()
            (apt / 'sources.list.d').mkdir()
            (apt / 'apt.conf.d/99stretch-archive').write_text('insecure legacy settings\n')
            (apt / 'apt.conf.d/unrelated').write_text('keep\n')
            (apt / 'sources.list').write_text('deb http://deb.debian.org/debian bookworm main contrib non-free non-free-firmware\ndeb http://security.debian.org/debian-security bookworm-security main contrib non-free non-free-firmware\ndeb http://deb.debian.org/debian bookworm-updates main contrib non-free non-free-firmware\ndeb https://example.org/repo stable main\n')
            play = apt / 'test.yml'
            play.write_text('''---
- hosts: localhost
  gather_facts: false
  vars:
    ansible_facts:
      distribution: Debian
      distribution_major_version: '13'
    apt_maintenance_root: "{{ lookup('env', 'TEST_APT_ROOT') }}"
  roles:
    - apt_maintenance
''')
            env = dict(os.environ, ANSIBLE_ROLES_PATH=str(ROOT / 'roles'), TEST_APT_ROOT=d, ANSIBLE_LOCAL_TEMP=str(apt / 'ansible-tmp'))
            def run():
                result = subprocess.run(['ansible-playbook', '-i', 'localhost,', '-c', 'local', str(play)], env=env, text=True, capture_output=True)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                return result.stdout
            run()
            self.assertFalse((apt / 'apt.conf.d/99stretch-archive').exists())
            self.assertTrue((apt / 'apt.conf.d/unrelated').exists())
            self.assertEqual((apt / 'apt.conf.d/20auto-upgrades').read_text(), 'APT::Periodic::Update-Package-Lists "1";\n')
            self.assertEqual((apt / 'sources.list').read_text(), 'deb https://example.org/repo stable main\n')
            sources = (apt / 'sources.list.d/debian.sources').read_text()
            self.assertIn('Suites: trixie trixie-updates', sources)
            self.assertIn('Suites: trixie-security', sources)
            self.assertIn('Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg', sources)
            self.assertIn('changed=0', run())
            (apt / 'sources.list').unlink()
            self.assertIn('changed=0', run())
            self.assertFalse((apt / 'sources.list').exists())

if __name__ == '__main__':
    unittest.main()
