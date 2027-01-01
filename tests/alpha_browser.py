"""Run the same HTTP code as the Alpha APK on a desktop JVM."""
import os, subprocess, tempfile
from pathlib import Path
from playwright.sync_api import sync_playwright

with tempfile.TemporaryDirectory() as temp:
    folder = Path(temp)
    src = folder / 'Harness.java'
    src.write_text('''package io.tofo.app.alpha;
import java.io.*;
class Harness {
 public static void main(String[] args)throws Exception {
  NasHttpServer server=new NasHttpServer(0,new File(args[0]),true,"admin",args[1],false,null);
  server.start();
  System.out.println(server.port());
  System.in.read();
  server.stop();
 }
}''')
    compiler = ['java','-jar',os.environ['ECJ'],'-proc:none','-17'] if 'ECJ' in os.environ else ['javac']
    subprocess.run(compiler+['-d',temp,'android/alpha/FilesApi.java','android/alpha/NasHttpServer.java',
                             'tests/AlphaHttp.java',str(src)],check=True)
    subprocess.run(['java','-cp',temp,'io.tofo.app.alpha.AlphaHttp',str(folder/'samples')],check=True)
    password = os.urandom(8).hex()
    server = subprocess.Popen(['java','-cp',temp,'io.tofo.app.alpha.Harness',str(folder/'files'),password],
                              stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
    try:
        url='http://127.0.0.1:'+str(int(server.stdout.readline()))+'/'
        with sync_playwright() as pw:
            browser=pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
            page=browser.new_page(http_credentials={'username':'admin','password':password})
            page.set_default_timeout(6000)
            page.goto(url)
            page.locator('#pick').set_input_files({'name':'日落 1.txt','mimeType':'text/plain','buffer':b'tofo'})
            page.locator('#send').click()
            link=page.get_by_text('日落 1.txt')
            with page.expect_download() as event:link.click()
            assert event.value.path().read_bytes()==b'tofo'
            page.get_by_text('刷新状态').click()
            link.wait_for()
            browser.close()
            print('Browser: HTTP auth, upload, download and manual refresh passed')
    finally:
        server.communicate(input='q',timeout=5)
