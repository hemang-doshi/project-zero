#!/usr/bin/env python3
"""Build unsigned development app bundles without installing or launching them."""
import os
import json
from pathlib import Path
import plistlib
import shutil
import subprocess
root=Path(__file__).resolve().parents[1]
subprocess.run(['python3',str(root/'tools/release-gen.py'),'--check'],check=True)
release=json.loads((root/'core/release/manifest.json').read_text())
subprocess.run(['swift','build','--package-path',str(root/'apps/macos'),'-c','release'],check=True)
binaries=Path(subprocess.check_output(['swift','build','--package-path',str(root/'apps/macos'),'-c','release','--show-bin-path'],text=True).strip())
build=root/'.runtime/v03-build'
if build.exists():shutil.rmtree(build)
for executable,name,identifier in [('ZeroApp','Zero','dev.projectzero.menu'),('ZeroMacObserve','Zero Observer','dev.projectzero.observer'),('ZeroAudio','Zero Audio','dev.projectzero.audio')]:
 app=build/f'{name}.app';contents=app/'Contents';(contents/'MacOS').mkdir(parents=True,exist_ok=True)
 shutil.copy2(binaries/executable,contents/'MacOS'/executable)
 info={'CFBundleName':name,'CFBundleIdentifier':identifier,'CFBundleExecutable':executable,'CFBundlePackageType':'APPL','CFBundleVersion':release['build'],'CFBundleShortVersionString':release['version'],'ZeroBuild':release['build'],'LSUIElement':executable != 'ZeroApp','NSMicrophoneUsageDescription':'Transcribe push-to-talk speech locally. Project Zero retains only the final transcript.','NSAudioCaptureUsageDescription':'Measure only Spotify output levels for the desk waveform. No audio is recorded or transmitted.','NSAppleEventsUsageDescription':'Read Spotify track, artist and playback state for your Zero status display. Playback is never controlled.'}
 with (contents/'Info.plist').open('wb') as f:plistlib.dump(info,f)
 subprocess.run(['codesign','--force','--sign','Project Zero Local Release',str(app)],check=True)
 print(app)

app=build/'Zero.app'
for executable,package in [('zero','./cli/cmd/zero'),('zerod','./core/cmd/zerod')]:
 subprocess.run(['go','build','-o',str(app/'Contents/MacOS'/executable),package],cwd=root,check=True)
helpers=app/'Contents/Helpers';helpers.mkdir(exist_ok=True)
shutil.copytree(build/'Zero Observer.app',helpers/'Zero Observer.app',dirs_exist_ok=True)
shutil.copytree(build/'Zero Audio.app',helpers/'Zero Audio.app',dirs_exist_ok=True)
resources=app/'Contents/Resources';resources.mkdir(exist_ok=True)
shutil.copy2(root/'tools/install-release.py',resources/'install-release.py')
fluid_bundle=binaries/'FluidAudio_FluidAudio.bundle'
if not fluid_bundle.is_dir():raise RuntimeError('FluidAudio 0.15.6 resource bundle not found in release build')
shutil.copytree(fluid_bundle,resources/fluid_bundle.name,dirs_exist_ok=True)
licenses=resources/'Licenses';licenses.mkdir(exist_ok=True)
fluid_license=root/'apps/macos/.build/checkouts/FluidAudio/LICENSE'
if not fluid_license.is_file():
 fluid_licenses=[p/'LICENSE' for p in (root/'apps/macos/.build/checkouts').iterdir() if p.name.lower().startswith('fluidaudio') and (p/'LICENSE').is_file()]
 if len(fluid_licenses)!=1:raise RuntimeError('FluidAudio 0.15.6 license checkout is missing or ambiguous')
 fluid_license=fluid_licenses[0]
shutil.copy2(fluid_license,licenses/'FluidAudio-0.15.6-APACHE-2.0.txt')
shutil.copy2(root/'core/skills/NOTICE.md',licenses/'Hermes-Self-Evolution-Provenance.md')
subprocess.run(['codesign','--force','--deep','--sign','Project Zero Local Release',str(app)],check=True)
