"""Exercise remote HEVC compatibility playback and poster loading without user files."""
from network import Node
from playwright.sync_api import sync_playwright
import base64
import os
from pathlib import Path
import subprocess
import tempfile
import urllib.parse

with tempfile.TemporaryDirectory() as folder:
    a = Node(folder, 'Desktop')
    shared = Path(folder) / 'video'
    shared.mkdir()
    b = Node(folder, 'Phone', [dict(Dir=str(shared), Alias='手机相册')])
    try:
        a.pair(b)
        vid = shared / '手机 旅行.mp4'
        remote = '手机相册/' + vid.name
        subprocess.run(['ffmpeg', '-v', 'error', '-f', 'lavfi', '-i', 'testsrc2=size=480x270:rate=25',
                        '-f', 'lavfi', '-i', 'anullsrc=r=44100:cl=stereo', '-t', '12', '-c:v', 'libx265',
                        '-x265-params', 'pools=none:log-level=error', '-tag:v', 'hvc1', '-c:a', 'aac', str(vid)], check=True)
        meta = a.api('poster', node=b.id, path=remote)
        assert meta['Codec'] == 'hevc' and meta['Duration'] >= 11 and base64.b64decode(meta['Poster']).startswith(b'\xff\xd8')
        u = a.url.split('#')[0]+'api/compat?'+urllib.parse.urlencode(dict(node=b.id, path=remote))
        with a.client.open(u) as res:
            assert b'#EXT-X-ENDLIST' in res.read()
        with a.client.open(u+'&segment=1') as res:
            blob = res.read()
        codecs = subprocess.check_output(['ffprobe','-v','error','-show_entries','stream=codec_name,width,height',
                                          '-of','csv','pipe:0'], input=blob)
        assert b'h264,480,270' in codecs and b'aac' in codecs
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
            page = browser.new_page()
            page.set_default_timeout(15000)
            errors = []
            page.on('pageerror',lambda e: errors.append(str(e)))
            page.on('response',lambda r: print(r.status,r.url.split('?')[0]) if r.status>=400 else None)
            # Force exactly the audio-only track in the raw browser response.
            # The authorized transcode request still reads the original HEVC file.
            audio = Path(folder) / 'audio.mp4'
            subprocess.run(['ffmpeg','-v','error','-i',str(vid),'-vn','-c:a','copy',str(audio)], check=True)
            page.route('**/api/file?*', lambda r: r.fulfill(path=str(audio),content_type='video/mp4'))
            page.goto(a.url)
            page.locator('nav').get_by_text('影音', exact=True).click()
            page.locator('.album .film img').first.wait_for()
            page.locator('.album').first.click()
            page.locator('.film img').first.wait_for()
            page.get_by_text(vid.name, exact=True).first.click()
            page.locator('video').wait_for()
            button = page.get_by_text('兼容播放',exact=True)
            page.wait_for_function("()=>{const v=document.querySelector('video');return v && !v.videoWidth && v.currentTime>0.15}")
            page.locator('button[aria-pressed=true]').filter(has_text='兼容播放').wait_for()
            assert button.is_visible()
            page.wait_for_function("""()=>{const v=document.querySelector('video');return v && v.videoWidth>0 &&
              v.currentTime>0.25 && v.getVideoPlaybackQuality().totalVideoFrames>1}""")
            page.locator('video').evaluate("v=>v.currentTime=8.2")
            page.wait_for_function("""()=>{const v=document.querySelector('video');return !v.seeking && v.currentTime>8.5}""")
            assert page.locator('video').evaluate("""v=>new Promise(ok=>v.requestVideoFrameCallback((_,m)=>ok(m.mediaTime>8)))""")
            assert not errors, errors
            browser.close()
            print('HEVC poster, remote H.264/AAC compatibility playback, decoded frames and seek passed')
    finally:
        a.stop()
        b.stop()
