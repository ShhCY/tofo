package io.tofo.app.alpha;
import java.io.*;
import java.net.*;
import java.net.http.*;
import java.util.*;

public class AlphaHttp {
    static HttpClient client=HttpClient.newHttpClient();
    static String base;
    static HttpRequest.Builder request(String path){
        return HttpRequest.newBuilder(URI.create(base+path)).header("Authorization","Basic "+
            Base64.getEncoder().encodeToString("admin:temporary".getBytes()));
    }
    static byte[] send(HttpRequest.Builder b,int status)throws Exception{
        HttpResponse<byte[]> response=client.send(b.build(),HttpResponse.BodyHandlers.ofByteArray());
        if(response.statusCode()!=status)throw new AssertionError(response.statusCode()+" expected "+status);
        return response.body();
    }
    public static void main(String[] args)throws Exception{
        File root=new File(args[0]);
        int port=8088;
        for(int i=0;i<6;i++){
            NasHttpServer s=new NasHttpServer(port,root,true,"admin","temporary",false,null);
            System.out.println("cycle "+i);
            s.start();
            port=s.port();
            base="http://127.0.0.1:"+port;
            try{
                send(HttpRequest.newBuilder(URI.create(base+"/")),401);
                send(request("/health"),200);
                String path="/file/%E6%B5%8B%E8%AF%95+"+i+".bin";
                byte[] data=new byte[2*1024*1024];
                new Random(i).nextBytes(data);
                send(request(path).header("X-Tofo","1").PUT(HttpRequest.BodyPublishers.ofByteArray(data)),201);
                send(request(path).header("X-Tofo","1").PUT(HttpRequest.BodyPublishers.noBody()),409);
                if(!Arrays.equals(data,send(request(path),200)))throw new AssertionError();
                if(!Arrays.equals(Arrays.copyOfRange(data,3,30),send(request(path).header("Range","bytes=3-29"),206)))throw new AssertionError();
                if(!new String(send(request("/"),200)).contains("测试 "+i))throw new AssertionError();
                send(request("/file/..%2Fsecret"),404);
                send(request("/dav"),404);
            }finally{s.stop();}
        }
        System.out.println("6 cycles: auth, uptime, upload, no overwrite, Chinese names, download, ranges and isolation passed");
    }
}
