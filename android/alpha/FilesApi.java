package io.tofo.app.alpha;

import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.nio.file.Files;

final class FilesApi {
    static void route(String method,String target,Map<String,String> headers,InputStream in,OutputStream out,
                      File root,long started,NasHttpServer server)throws IOException{
        String path=target.split("[?]",2)[0];
        if(method.equals("PUT") && path.startsWith("/file/") && "1".equals(headers.get("x-tofo"))){
            long length=Long.parseLong(headers.getOrDefault("content-length","-1"));
            File f=file(root,path);
            if(f==null||length<0||length>1024L*1024*1024||length+67108864>root.getUsableSpace()){
                server.sendSimple(out,400,"Bad Request","名称无效、空间不足或文件超过 1 GB");return;
            }
            File tmp=File.createTempFile(".incoming",null,root);
            try{
                try(FileOutputStream dest=new FileOutputStream(tmp)){
                    byte[] buffer=new byte[65536];
                    while(length>0){
                        int count=in.read(buffer,0,(int)Math.min(length,buffer.length));
                        if(count<0)throw new EOFException();
                        dest.write(buffer,0,count);length-=count;
                    }
                }
                synchronized(server){
                    if(f.exists()){server.sendSimple(out,409,"Conflict","文件名已存在");return;}
                    Files.move(tmp.toPath(),f.toPath());
                }
                server.sendSimple(out,201,"Created","OK");
            }finally{tmp.delete();}
            return;
        }
        if(!method.equals("GET")&&!method.equals("HEAD")){server.sendSimple(out,405,"Method Not Allowed","");return;}
        if(path.equals("/health")){
            server.sendSimple(out,200,"OK","uptime_seconds="+(System.nanoTime()-started)/1000000000);return;
        }
        if(path.startsWith("/file/")){
            File f=file(root,path);
            if(f!=null&&f.isFile()){
                server.serveFileWithRange(f,method.equals("HEAD"),true,headers.get("range"),out);return;
            }
        }
        if(!path.equals("/")){server.sendSimple(out,404,"Not Found","");return;}
        StringBuilder page=new StringBuilder("<!doctype html><html lang=zh><meta charset=utf-8><meta name=viewport content='width=device-width,initial-scale=1'><title>来去 Alpha</title>"
          +"<style>body{max-width:680px;margin:8vh auto;padding:24px;font:16px/1.7 system-ui;color:#272322}a{display:block;padding:14px 0;border-bottom:1px solid #eee;color:#b64210;overflow-wrap:anywhere}button{background:#c2410c;color:white;padding:10px 18px;border:none;border-radius:8px}small{color:#666}</style>"
          +"<h1>来去 Alpha</h1><p>服务已运行 "+(System.nanoTime()-started)/1000000000+" 秒</p><button onclick='location.reload()'>刷新状态</button>"
          +"<h2>测试文件</h2><p><small>仅用于可信局域网。使用非敏感文件，单个最多 1 GB。</small></p>"
          +"<input type=file id=pick><button id=send>上传</button><p id=msg></p>"
          +"<script>send.onclick=async()=>{const f=pick.files[0];if(!f)return;send.disabled=true;msg.textContent='上传中…';try{const r=await fetch('/file/'+encodeURIComponent(f.name),{method:'PUT',headers:{'X-Tofo':'1'},body:f});if(r.ok)location.reload();else msg.textContent=await r.text()}catch{msg.textContent='上传中断'}finally{send.disabled=false}}</script>");
        File[] list=root.listFiles();
        if(list!=null)for(File f:list)if(f.isFile()&&!f.getName().startsWith(".")){
            String name=f.getName();
            page.append("<a href='/file/").append(URLEncoder.encode(name,"UTF-8")).append("'>")
                .append(name.replace("&","&amp;").replace("<","&lt;").replace(">","&gt;")).append(" · ").append(f.length()).append(" B</a>");
        }
        byte[] data=page.toString().getBytes(StandardCharsets.UTF_8);
        out.write(("HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\nX-Frame-Options: DENY\r\nCache-Control: no-store\r\nContent-Length: "+data.length+"\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.UTF_8));
        if(method.equals("GET"))out.write(data);
    }
    private static File file(File root,String path)throws IOException{
        String name=URLDecoder.decode(path.substring(6),"UTF-8");
        if(name.isEmpty()||name.startsWith(".")||name.contains("/")||name.contains("\\")||name.chars().anyMatch(ch->ch<32))return null;
        File f=new File(root,name).getCanonicalFile();
        return root.getCanonicalFile().equals(f.getParentFile())?f:null;
    }
}
