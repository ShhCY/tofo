"""Run with a v0.2 binary and optionally an older binary to test a rolling upgrade."""
import os
import sys
import subprocess
import tempfile
import urllib.parse

from playwright.sync_api import sync_playwright, expect
from network import Node


with tempfile.TemporaryDirectory() as folder:
    client = Node(folder, 'Desktop')
    version = sys.argv[1]
    if len(sys.argv) > 2:
        sys.argv[1] = sys.argv[2]
    peer = Node(folder, 'Phone')
    sys.argv[1] = version
    try:
        client.pair(peer)
        (peer.root / 'Work').mkdir()
        (peer.root / 'Work' / 'notes.md').write_text('# Test')
        peer.api('drop', b'sample', path='keep.txt')
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM', '/usr/bin/chromium'),
                                         args=['--no-sandbox'])
            page = browser.new_page()
            page.set_default_timeout(10000)
            page.goto(client.url)
            page.locator('nav').get_by_text('文档', exact=True).click()
            page.locator('.album').get_by_text('Work', exact=True).click()
            page.get_by_text('notes.md', exact=True).wait_for()
            page.locator('nav').get_by_text('快传', exact=True).click()
            entry = page.locator('.entry').filter(has_text='keep.txt')
            expect(entry).to_be_enabled()
            # A single lost state request must not destroy the local session.
            page.route('**/api/state*', lambda route: route.abort(), times=1)
            page.get_by_title('刷新').click()
            page.get_by_role('status').filter(has_text='正在重连').wait_for()
            expect(entry).to_be_enabled()
            peer.stop()
            expect(entry).to_be_disabled(timeout=18000)
            # Restart on the same address, preserving the original device identity.
            peer.process = subprocess.Popen(
                [version, '-bind', '127.0.0.1', '-port', str(urllib.parse.urlparse(peer.addr).port),
                 '-dir', str(peer.root), '-name', 'Phone', '-home', str(peer.root)+'-private'],
                stdout=subprocess.PIPE, text=True)
            state = dict(peer.process.stdout.readline().strip().split(' ', 1) for _ in range(4))
            assert state['ID'] == peer.id
            expect(entry).to_be_enabled(timeout=16000)
            assert page.get_by_role('heading', name='快传', exact=True).is_visible()
            peer_path = client.api('quick', node=peer.id)[0]['Path']
            assert client.api('file', node=peer.id, path=peer_path) == b'sample'
            browser.close()
            print('Directory view, transient session failure, offline state, restart and recovery passed')
    finally:
        peer.stop()
        client.stop()
