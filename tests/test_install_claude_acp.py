import importlib.util,subprocess,sys,tempfile,unittest
from pathlib import Path
T=Path(__file__).parents[1]/'tools/install-claude-acp.py'
def run(*a):return subprocess.run([sys.executable,str(T),*a],capture_output=True,text=True)
class InstallClaudeAcpTest(unittest.TestCase):
 def test_dry_run_prints_pinned_package(self):
  with tempfile.TemporaryDirectory() as d:
   r=run('--data',d,'--dry-run');self.assertEqual(r.returncode,0,r.stderr)
   self.assertIn('@agentclientprotocol/claude-agent-acp@0.99.0',r.stdout)
   self.assertIn(f'--prefix {d}/toolchains/claude-agent-acp-0.99.0',r.stdout)
   self.assertIn('--no-audit --no-fund --ignore-scripts=false',r.stdout)
   self.assertIn(f'{d}/toolchains/claude-agent-acp-0.99.0/node_modules/.bin/claude-agent-acp --version',r.stdout)
   self.assertFalse((Path(d)/'toolchains').exists())
 def test_data_is_required(self):
  r=run('--dry-run');self.assertNotEqual(r.returncode,0);self.assertIn('--data',r.stderr)
 def test_version_match_tolerates_prefix(self):
  s=importlib.util.spec_from_file_location('i',T);m=importlib.util.module_from_spec(s);s.loader.exec_module(m)
  self.assertTrue(m.is_pinned('claude-agent-acp 0.99.0\n'));self.assertTrue(m.is_pinned('0.99.0'))
  self.assertFalse(m.is_pinned('0.99.01'));self.assertFalse(m.is_pinned('10.99.0'));self.assertFalse(m.is_pinned('0.98.0'))
if __name__=='__main__':unittest.main()
