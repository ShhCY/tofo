package io.tofo.app;

import android.app.*;
import android.content.*;
import android.net.wifi.WifiManager;
import android.os.*;
import java.io.*;
import java.net.*;
import java.util.*;

public class Share extends Service {
    static volatile String status="共享已停止",local="",lan="";
    static volatile boolean running;
    private java.lang.Process child;
    private volatile boolean stopped;
    private SharedPreferences prefs;
    private PowerManager.WakeLock cpu;
    private WifiManager.WifiLock wifi;

    private volatile String currentIPs="",read="";
    private PrintWriter control;
    public IBinder onBind(Intent intent){return null;}

    private synchronized void event(String line){
        String history=new Date()+"  "+line+"\n"+prefs.getString("events","");
        prefs.edit().putString("events",history.substring(0,Math.min(5000,history.length()))).apply();
    }
    private String ips(){
        List<String> result=new ArrayList<>();
        try {
            for(NetworkInterface nic: Collections.list(NetworkInterface.getNetworkInterfaces())){
                for(InetAddress ip:Collections.list(nic.getInetAddresses())){
                    if(ip instanceof Inet4Address && (ip.isSiteLocalAddress()||ip.isLinkLocalAddress()))result.add(ip.getHostAddress());
                }
            }
        }catch(Exception e){return currentIPs;}
        return String.join(",",result);
    }
    private final VideoFrame frames=new VideoFrame();
    private WifiManager.MulticastLock multicast;
    private static volatile long since,last;
    private static volatile String health="";
    private final java.util.concurrent.ScheduledExecutorService checks=java.util.concurrent.Executors.newSingleThreadScheduledExecutor();
    private int misses;
    static String diagnostics(){
        if(!running)return "";
        long t=(SystemClock.elapsedRealtime()-since)/1000;
        return "\n"+health+" · 已运行 "+(t/3600)+" 小时 "+(t/60%60)+" 分钟"+
            "\n最近访问　"+(last<=0?"暂无":android.text.format.DateFormat.format("MM-dd HH:mm:ss",last));
    }
    private boolean healthy(String endpoint){
        try(Socket socket=new Socket()){
            int port=new URI(endpoint).getPort();
            socket.connect(new InetSocketAddress("127.0.0.1",port),1500);
            socket.setSoTimeout(4200);
            PrintWriter out=new PrintWriter(socket.getOutputStream(),true);
            out.print("GET /api/health HTTP/1.1\r\nHost: 127.0.0.1:"+port+"\r\nConnection: close\r\n\r\n");
            out.flush();
            BufferedReader resp=new BufferedReader(new InputStreamReader(socket.getInputStream()));
            String statusLine=resp.readLine();
            if(statusLine==null||!statusLine.startsWith("HTTP/1.1 204"))return false;
            for(String s=resp.readLine();s!=null&&!s.isEmpty();s=resp.readLine()){
                if(s.toLowerCase(Locale.ROOT).startsWith("x-last-access:"))last=Long.parseLong(s.substring(s.indexOf(':')+1).trim());
            }
            return true;
        }catch(Exception e){return false;}
    }
    private void checkNetwork(){
        String value=ips(),endpoint;
        PrintWriter pipe;
        synchronized(this){
            if(stopped||local.isEmpty())return;
            endpoint=local;pipe=control;
        }
        if(pipe!=null&&!value.equals(currentIPs)){
            currentIPs=value;
            event("网络变化　"+(value.isEmpty()?"等待局域网":value));
            pipe.println(value);
        }
        boolean ok=healthy(endpoint);
        synchronized(this){
            if(stopped||!endpoint.equals(local))return;
            if(ok){
                if(misses>0)event("健康检查恢复正常");
                misses=0;
                health="HTTP 与 HTTPS 正常";
            }else{
                misses++;
                health="服务检查失败 "+misses+"/3";
                event(health);
                if(misses>=3&&child!=null){
                    event("连续三次无响应，重新启动共享进程");
                    child.destroyForcibly();
                    misses=0;
                }
            }
        }
    }
    @SuppressWarnings("deprecation")
    private void stayAwake(){
        if(!prefs.getBoolean("keep",false))return;
        try{
            cpu=getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"Tofo:Sharing");
            cpu.acquire();
            WifiManager wm=getApplicationContext().getSystemService(WifiManager.class);
            wifi=wm.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF,"Tofo:LAN");
            wifi.acquire();
            event("已请求熄屏保持连接");
        }catch(RuntimeException e){event("系统限制了熄屏保持连接");}
    }
    @Override public int onStartCommand(Intent intent,int flags,int id){
        if(running)return START_STICKY;
        prefs=getSharedPreferences("node",MODE_PRIVATE);
        NotificationManager nm=getSystemService(NotificationManager.class);
        nm.createNotificationChannel(new NotificationChannel("share","共享服务",NotificationManager.IMPORTANCE_LOW));
        PendingIntent open=PendingIntent.getActivity(this,0,new Intent(this,Main.class),PendingIntent.FLAG_IMMUTABLE);
        startForeground(1,new Notification.Builder(this,"share").setContentTitle("来去 Tofo · 正在共享")
            .setContentText("点此查看本机或停止服务").setContentIntent(open).setSmallIcon(android.R.drawable.stat_sys_upload).build());
        running=true;
        status=intent==null?"系统正在恢复共享…":"正在启动…";
        event(status);
        stayAwake();
        since=SystemClock.elapsedRealtime();last=0;health="等待服务检查";
        try{
            WifiManager manager=getApplicationContext().getSystemService(WifiManager.class);
            multicast=manager.createMulticastLock("Tofo:Discovery");
            multicast.acquire();
        }catch(RuntimeException e){event("Wi-Fi 组播受限，仍可手动设置地址");}
        checks.scheduleWithFixedDelay(this::checkNetwork,4,12,java.util.concurrent.TimeUnit.SECONDS);
        new Thread(this::supervise,"TofoService").start();
        return START_STICKY;
    }
    private void supervise(){
        int attempt=0;
        try{
            while(!stopped){
                long started=SystemClock.elapsedRealtime();
                boolean ready=false;
                try{
                    ready=serve();
                }catch(Exception e){
                    if(stopped)return;
                    event("服务异常　"+e.getMessage());
                    ready=!local.isEmpty();
                }
                synchronized(this){
                    if(stopped)return;
                    control=null;
                    if(child!=null)child.destroy();
                    child=null;
                    local=lan=read="";
                    if(SystemClock.elapsedRealtime()-started>300000)attempt=0;
                    if(!ready||++attempt>3){
                        if(!status.startsWith("服务异常"))status="服务异常，请查看最近运行日志";
                        break;
                    }
                    status="连接中断，正在恢复共享（"+attempt+"/3）";
                    event(status);
                }
                SystemClock.sleep(1000L<<attempt);
            }
        }finally{if(!stopped)stopSelf();}
    }
    private boolean serve() throws Exception {
        List<String> args=new ArrayList<>(Arrays.asList(getApplicationInfo().nativeLibraryDir+"/libtofo.so",
            "-home",getFilesDir().toString()));
        for(String key: new String[]{"port","name","mounts","quick","bind"}){
            String value=prefs.getString(key,"");
            if(!value.isEmpty()){args.add("-"+key);args.add(value);}
        }

        java.lang.Process process;
        synchronized(this){
            if(stopped)return false;
            currentIPs=ips();
            args.add("-ips");args.add(currentIPs);
            child=process=new ProcessBuilder(args).redirectErrorStream(true).start();
            control=new PrintWriter(process.getOutputStream(),true);
        }
        try(BufferedReader in=new BufferedReader(new InputStreamReader(process.getInputStream()))){
            String line;
            while((line=in.readLine())!=null){
                synchronized(this){
                    if(stopped)return false;
                    if(line.startsWith("LOCAL ")){local=line.substring(6);health="等待服务检查";misses=0;}
                    else if(line.startsWith("THUMB "))frames.render(line,control);
                    else if(line.startsWith("LAN ")){
                        lan=line.substring(4).split(",")[0];
                        if(lan.startsWith("https://127."))lan="";
                        status=(lan.isEmpty()?"等待局域网，请检查所选网络":"服务运行中\n"+lan)+read;
                        event(lan.isEmpty()?"局域网不可用":"共享地址　"+lan);
                    }else if(line.startsWith("READ ")){
                        read="\n只读口令　"+line.substring(5);
                        status+=read;
                    }else if(!line.startsWith("ID ")){
                        if(local.isEmpty())status="服务异常　"+line;
                        if(!line.contains("http: TLS handshake error"))event(line);
                    }
                }
            }
        }
        int exit=process.waitFor();
        if(!stopped)event("共享进程退出　"+exit);
        return !local.isEmpty();
    }
    @Override public void onTimeout(int id,int type){
        event("系统已达到后台服务时限，请返回应用重新启动");
        status="已达到后台服务时限，请重新启动";
        stopSelf();
    }
    @Override public synchronized void onDestroy(){
        stopped=true;
        checks.shutdownNow();frames.close();
        if(multicast!=null&&multicast.isHeld())multicast.release();
        if(child!=null)child.destroy();
        if(wifi!=null&&wifi.isHeld())wifi.release();
        if(cpu!=null&&cpu.isHeld())cpu.release();
        if(!status.startsWith("服务异常")&&!status.startsWith("已达到"))status="共享已停止";
        event("停止服务");
        local=lan="";
        running=false;
        super.onDestroy();
    }
}
