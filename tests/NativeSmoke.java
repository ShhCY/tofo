package io.tofo.app;
import java.net.*;
import java.nio.file.*;
import java.nio.charset.StandardCharsets;
import org.json.JSONObject;

public class NativeSmoke {
    private static void check(boolean ok){if(!ok)throw new AssertionError();}
    private static String request(String endpoint,String cookie,String body,int status)throws Exception{
        HttpURLConnection connection=(HttpURLConnection)URI.create(endpoint).toURL().openConnection();
        connection.setConnectTimeout(3000);
        connection.setReadTimeout(5000);
        if(cookie!=null)connection.setRequestProperty("Cookie",cookie);
        if(body!=null){
            connection.setDoOutput(true);
            connection.setRequestProperty("X-Tofo","1");
            connection.getOutputStream().write(body.getBytes(StandardCharsets.UTF_8));
        }
        check(connection.getResponseCode()==status);
        String result=connection.getHeaderField("Set-Cookie");
        if(status<400)connection.getInputStream().readAllBytes();
        connection.disconnect();
        return result;
    }
    public static void main(String[] args)throws Exception{
        Path home=Paths.get(args[0]);
        int port;
        try(ServerSocket socket=new ServerSocket(0,0,InetAddress.getByName("127.0.0.1"))){port=socket.getLocalPort();}
        JSONObject opts=new JSONObject().put("Name","手机 🚢").put("Home",home.toString())
           .put("Bind","127.0.0.1").put("LocalPort",port).put("Port",0);
        String base="http://127.0.0.1:"+port+"/";
        String cookie=null;
        check(Recovery.delay(30)==60 && Recovery.shouldRestart(3)&& !Recovery.shouldRestart(2));
        for(int i=0;i<6;i++){
            JSONObject info=Core.start(opts);
            String local=info.getString("Local");
            check(local.startsWith(base+"#owner="));
            check(Core.network("").getString("LAN").equals(info.getString("LAN")));
            request(base+"api/health",null,null,204);
            if(i==0)cookie=request(base+"api/login",null,new JSONObject().put("Secret",local.split("=")[1]).toString(),200).split(";")[0];
            request(base+"api/state",cookie,null,i<5?200:401);
            if(i==4)request(base+"api/logout",cookie,"{}",200);
            Core.stop();
            Core.stop();
            try(ServerSocket conflict=new ServerSocket(port,0,InetAddress.getByName("127.0.0.1"))){
                try{Core.start(opts);throw new AssertionError();}catch(IllegalStateException expected){check(Recovery.transientError(expected.getMessage()));}
            }
        }
        System.out.println("JNI: six cycles, TLS checks, port conflict, restart, owner restoration and logout passed");
    }
}
