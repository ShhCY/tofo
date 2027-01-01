"""Bundle the Windows GUI and checked third-party media tools for local testing."""
import hashlib
from pathlib import Path
import shutil
import sys
from zipfile import ZipFile, ZIP_DEFLATED

root = Path(__file__).resolve().parents[1]
archive, notices, output = map(Path, sys.argv[1:])
build = 'ffmpeg-9.1-essentials_build'
checksum = 'b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd'
with archive.open('rb') as file:
    if hashlib.file_digest(file, 'sha256').hexdigest() != checksum:
        raise ValueError('Unexpected FFmpeg archive, check docs/Build.md')
source = f"""Tofo runs ffmpeg.exe and ffprobe.exe as separate programs.
FFmpeg 9.1 essentials (unmodified binaries from Gyan, GPLv3)
https://www.gyan.dev/ffmpeg/builds/packages/{build}.zip
SHA-256 {checksum}
Upstream source version identified by the distributor
https://github.com/FFmpeg/FFmpeg/commit/74e4393595
https://github.com/FFmpeg/FFmpeg/archive/74e4393595.zip
Build configuration and full license are in README.txt and LICENSE.
"""
output.parent.mkdir(parents=True, exist_ok=True)
with ZipFile(archive) as tools, ZipFile(output, 'w', compression=ZIP_DEFLATED, compresslevel=6) as package:
    package.write(root/'release/Tofo.exe', 'Tofo.exe')
    package.write(root/'README.md','README.md')
    package.write(root/'docs/Release-0.7.0-alpha.1.md', 'docs/Release-0.7.0-alpha.1.md')
    package.write(notices,'Third-Party-Notices.txt')
    package.writestr('media/SOURCE.txt', source)
    for component in ('bin/ffmpeg.exe', 'bin/ffprobe.exe', 'LICENSE', 'README.txt'):
        with tools.open(f'{build}/{component}') as src, package.open('media/'+Path(component).name,'w') as dst:
            shutil.copyfileobj(src, dst)
