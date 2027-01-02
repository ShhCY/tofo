package io.tofo.app;
import java.net.*;
import org.json.JSONObject;

public class NativeSmoke {
    private static void check(boolean ok){if(!ok)throw new AssertionError();}
 public static void main(String[] args)throws Exception{
 JSONObject opts=new JSONObject().put("Name","来去 🚢").put("Home",args[0]).put("Bind","127.0.0.1").put("Port",0);
 check(Recovery.delay(30)==60 && Recovery.shouldRestart(3)&&!Recovery.shouldRestart(2));
 try(ServerSocket occupied=new ServerSocket(0)){
 try{Core.start(new JSONObject(opts.toString()).put("Port",occupied.getLocalPort()));throw new AssertionError();}catch(IllegalStateException ok){}
 }
 for(int i=0;i<6;i++){
 JSONObject result=Core.start(opts);
 check(result.getString("LAN").startsWith("https://")&&!result.has("Local"));
 check(Core.command("{\"Op\":\"health\"}").getInt("Pending")==0);
 check(Core.command("{\"Op\":\"list\"}").getBoolean("Guest"));
 Core.network("192.168.12.34");Core.stop();Core.stop();
 }
 System.out.println("JNI: six restart cycles, single TLS probe, native list, network updates and port conflict passed");
 }
}
