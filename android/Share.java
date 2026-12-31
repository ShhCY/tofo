package io.tofo.app;

import android.app.*;
import android.content.*;
import android.os.*;
import java.io.*;
import java.util.*;

public class Share extends Service {
    static volatile String status="共享已停止",local="",lan="",log="";
    static volatile boolean running;
    private java.lang.Process child;
    private boolean stopped;
    public IBinder onBind(Intent intent){return null;}
    static void event(String line){
        log=new Date()+"  "+line+"\n"+log;
        if(log.length()>5000)log=log.substring(0,5000);
    }
    public int onStartCommand(Intent intent,int flags,int id){
        if(running)return START_NOT_STICKY;
        NotificationManager nm=getSystemService(NotificationManager.class);
        nm.createNotificationChannel(new NotificationChannel("share","共享服务",NotificationManager.IMPORTANCE_LOW));
        PendingIntent open=PendingIntent.getActivity(this,0,new Intent(this,Main.class),PendingIntent.FLAG_IMMUTABLE);
        startForeground(1,new Notification.Builder(this,"share").setContentTitle("来去 Tofo · 正在共享")
            .setContentText("点此查看本机或停止服务").setContentIntent(open).setSmallIcon(android.R.drawable.stat_sys_upload).build());
        running=true;
        status="正在启动…";
        event(status);
        new Thread(()->serve(intent)).start();
        return START_NOT_STICKY;
    }
    void serve(Intent intent){
        SharedPreferences p=getSharedPreferences("node",MODE_PRIVATE);
        List<String> args=new ArrayList<>(Arrays.asList(getApplicationInfo().nativeLibraryDir+"/libtofo.so",
            "-home",getFilesDir().toString(),"-ips",intent.getStringExtra("ips")));
        for(String key: new String[]{"port","name","dir","alias","quick","bind"}){
            String value=p.getString(key,"");
            if(!value.isEmpty()){args.add("-"+key);args.add(value);}
        }
        if(p.getBoolean("ro",false))args.add("-ro");
        try{
            synchronized(this){
                if(stopped)return;
                child=new ProcessBuilder(args).redirectErrorStream(true).start();
            }
            try(BufferedReader in=new BufferedReader(new InputStreamReader(child.getInputStream()))){
                String line;
                while((line=in.readLine())!=null){
                    synchronized(this){
                        if(stopped)return;
                        if(line.startsWith("LOCAL "))local=line.substring(6);
                        else if(line.startsWith("LAN ")){
                            lan=line.substring(4).split(",")[0];
                            status="服务运行中\n"+lan;
                            event(status);
                        }else if(line.startsWith("READ "))status+="\n只读口令　"+line.substring(5);
                        else if(!line.startsWith("ID ")){if(local.isEmpty())status="服务异常　"+line;event(line);}
                    }
                }
            }
        }catch(Exception e){status="服务异常　"+e.getMessage();event(status);}
        finally{synchronized(this){if(!stopped)stopSelf();}}
    }
    public void onTimeout(int id,int type){event("系统限制后台运行时间");stopSelf();}
    @Override public synchronized void onDestroy(){
        stopped=true;
        if(child!=null)child.destroy();
        if(!status.startsWith("服务异常"))status="共享已停止";
        event("停止服务");
        local=lan="";
        running=false;
        super.onDestroy();
    }
}
