package io.tofo.app;

import java.nio.charset.StandardCharsets;
import org.json.JSONObject;

// JNI uses UTF-8 byte arrays to preserve non-BMP file and device names.
final class Core {
    static {System.loadLibrary("tofo");}
    private static native byte[] exchange(int operation,byte[] data);
    private static String call(int operation,String value){
        byte[] response=exchange(operation,value.getBytes(StandardCharsets.UTF_8));
        if(response==null)throw new IllegalArgumentException("请求过大");
        String s=new String(response,StandardCharsets.UTF_8);
        if(s.startsWith("Error: "))throw new IllegalStateException(s.substring(7));
        return s;
    }
    static JSONObject start(JSONObject opts) throws Exception{return new JSONObject(call(1,opts.toString()));}
    static void stop(){call(2,"");}
    static JSONObject network(String ips) throws Exception{return new JSONObject(call(3,ips));}
    static JSONObject command(String data)throws Exception{return new JSONObject(call(6,data));}
    static String thumbnail(){return call(4,"");}
    static void frame(String data){call(5,data);}
}
