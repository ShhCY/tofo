// Lock acquisition and sticky restart adapted from LiteFerry nas/NasService.java,
// Apache-2.0 (licenses/LiteFerry.txt). Tofo renews locks while sharing and
// hosts the Go server in this service process instead of starting a child.
package io.tofo.app;

import android.app.*;
import android.content.*;
import android.net.*;
import android.net.wifi.WifiManager;
import android.os.*;
import java.io.*;
import java.net.*;
import java.util.*;
import java.util.concurrent.*;
import org.json.JSONObject;

public final class Share extends Service {
    static volatile String status="共享已停止",local="",lan="",health="";
    static volatile boolean running;
    static volatile long since,last;
    private static final ScheduledExecutorService worker=Executors.newSingleThreadScheduledExecutor();
    private ScheduledFuture<?> monitor;
    private volatile boolean stopped;
    private SharedPreferences prefs;
    private PowerManager.WakeLock wakeLock;
    private WifiManager.WifiLock wifiLock;
    private WifiManager.MulticastLock multicast;
    private final VideoFrame frames=new VideoFrame();
    private String currentIPs="";
    private boolean active;
    private int misses,retries;
    private long renewed,retryAt;
    private ConnectivityManager.NetworkCallback network;
    public IBinder onBind(Intent intent){return null;}
    static synchronized void record(SharedPreferences prefs,String line){
        String history=new Date()+"  "+line+"\n"+prefs.getString("events","");
        prefs.edit().putString("events",history.substring(0,Math.min(5000,history.length()))).apply();
    }
    private void event(String line){record(prefs,line);}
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
    static String diagnostics(){
        if(!running)return "";
        long t=(SystemClock.elapsedRealtime()-since)/1000;
        return "\n"+health+" · 已运行 "+(t/3600)+" 小时 "+(t/60%60)+" 分钟"+
            "\n最近访问　"+(last<=0?"暂无":android.text.format.DateFormat.format("MM-dd HH:mm:ss",last));
    }
    private int pendingRequests;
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
                if(s.toLowerCase(Locale.ROOT).startsWith("x-tofo-pending:"))pendingRequests=Integer.parseInt(s.substring(s.indexOf(':')+1).trim());
                if(s.toLowerCase(Locale.ROOT).startsWith("x-last-access:"))last=Long.parseLong(s.substring(s.indexOf(':')+1).trim());
            }
            return true;
        }catch(Exception e){return false;}
    }
    @SuppressWarnings("deprecation")
    private void acquireLocks(){
        WifiManager wm=getApplicationContext().getSystemService(WifiManager.class);
        try{
            multicast=wm.createMulticastLock("Tofo:Discovery");
            multicast.acquire();
        }catch(RuntimeException e){event("系统限制局域网组播");}
        if(!prefs.getBoolean("keep",true))return;
        try{
            PowerManager pm=getSystemService(PowerManager.class);
            wakeLock=pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"Tofo:NasWakeLock");
            wakeLock.setReferenceCounted(false);
            renewLock();
        }catch(RuntimeException e){event("系统限制 CPU 唤醒锁");}
        try{
            int mode=Build.VERSION.SDK_INT>=29 ? WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                    : WifiManager.WIFI_MODE_FULL_HIGH_PERF;
            wifiLock=wm.createWifiLock(mode,"Tofo:NasWifiLock");
            wifiLock.setReferenceCounted(false);
            wifiLock.acquire();
            event("已请求熄屏保持连接");
        }catch(RuntimeException e){event("系统限制 Wi-Fi 锁");}
    }
    private synchronized void renewLock(){
        if(stopped||wakeLock==null)return;
        long now=SystemClock.elapsedRealtime();
        if(!wakeLock.isHeld()||now-renewed>=TimeUnit.HOURS.toMillis(11)){
            wakeLock.acquire(TimeUnit.HOURS.toMillis(12));
            renewed=now;
        }
    }
    private void releaseLocks(){
        try{if(wakeLock!=null&&wakeLock.isHeld())wakeLock.release();}catch(RuntimeException ignored){}
        try{if(wifiLock!=null&&wifiLock.isHeld())wifiLock.release();}catch(RuntimeException ignored){}
        try{if(multicast!=null&&multicast.isHeld())multicast.release();}catch(RuntimeException ignored){}
    }
    private void notifyStatus(String line,boolean start){
        NotificationManager nm=getSystemService(NotificationManager.class);
        nm.createNotificationChannel(new NotificationChannel("share","共享服务",NotificationManager.IMPORTANCE_LOW));
        PendingIntent open=PendingIntent.getActivity(this,0,new Intent(this,Main.class),PendingIntent.FLAG_IMMUTABLE);
        Notification notification=new Notification.Builder(this,"share").setContentTitle("来去 Tofo · "+line)
            .setContentText("点此查看状态或停止共享").setContentIntent(open).setOngoing(true)
            .setSmallIcon(android.R.drawable.stat_sys_upload).build();
        if(start)startForeground(1,notification);else nm.notify(1,notification);
    }
    @Override public int onStartCommand(Intent intent,int flags,int id){
        if(running)return START_STICKY;
        prefs=getSharedPreferences("node",MODE_PRIVATE);
        if(!prefs.getBoolean("wanted",false)){stopSelf();return START_NOT_STICKY;}
        try{ notifyStatus("正在启动",true); }
        catch(RuntimeException failure){
            status="前台服务启动受限，请在应用内重新启动";
            event(status+" "+failure.getClass().getSimpleName());stopSelf();return START_NOT_STICKY;
        }
        running=true;
        since=SystemClock.elapsedRealtime();last=0;health="等待检查";
        status=intent==null?"系统正在恢复共享…":"正在启动…";
        event(status);
        acquireLocks();
        worker.execute(()->{
            if(stopped)return;
            try{
                List<ApplicationExitInfo> exits=getSystemService(ActivityManager.class).getHistoricalProcessExitReasons(null,0,1);
                if(!exits.isEmpty()&&exits.get(0).getTimestamp()>prefs.getLong("loggedExit",0)){
                    ApplicationExitInfo e=exits.get(0);
                    event("上次进程退出 "+new Date(e.getTimestamp())+" · 系统原因码 "+e.getReason());
                    prefs.edit().putLong("loggedExit",e.getTimestamp()).apply();
                }
            }catch(RuntimeException ignored){}
            try{Core.stop();frames.start();}catch(LinkageError err){fail("原生库加载失败，请重新安装");return;}
            tick(false);
        });
        monitor=worker.scheduleWithFixedDelay(()->tick(false),5,12,TimeUnit.SECONDS);
        try{
            network=new ConnectivityManager.NetworkCallback(){
                private void change(){worker.execute(()->tick(true));}
                @Override public void onAvailable(Network n){change();}
                @Override public void onLost(Network n){change();}
                @Override public void onLinkPropertiesChanged(Network n, LinkProperties p){change();}
            };
            getSystemService(ConnectivityManager.class).registerDefaultNetworkCallback(network);
        }catch(RuntimeException e){event("网络监听不可用，使用定期检查");}
        return START_STICKY;
    }
    private JSONObject config(String ips)throws Exception{
        int port=Integer.parseInt(prefs.getString("port","8443"));
        int admin=Integer.parseInt(prefs.getString("admin","8444"));
        if(port<1||admin<1||port>65535||admin>65535||port==admin)
            throw new IllegalArgumentException("请使用两个不同的有效端口");
        return new JSONObject().put("Home",getFilesDir().toString()).put("Name",prefs.getString("name",Build.MODEL))
            .put("IPs",ips).put("Port",port).put("LocalPort",admin)
            .put("Bind",prefs.getString("bind","0.0.0.0")).put("Quick",prefs.getString("quick",""))
            .put("Mounts",prefs.getString("mounts","[]"));
    }
    private synchronized void show(JSONObject info)throws Exception{
        if(stopped)return;
        local=info.getString("Local");
        String addr=info.getString("LAN").split(",")[0];
        lan=addr.startsWith("https://127.")?"":addr;
        status=(lan.isEmpty()?"等待局域网":"服务运行中\n"+lan);
        event(lan.isEmpty()?"等待局域网":"共享地址 "+lan);
        notifyStatus(lan.isEmpty()?"等待局域网":"正在共享",false);
    }
    private synchronized void fail(String reason){
        if(stopped)return;
        status=reason;
        event(reason);
        prefs.edit().putBoolean("wanted",false).apply();
        stopSelf();
    }
    private synchronized void retry(String reason){
        if(stopped)return;
        local=lan="";
        int wait=Recovery.delay(retries++);
        retryAt=SystemClock.elapsedRealtime()+wait*1000L;
        health="等待恢复";
        status=reason+"，"+wait+" 秒后重试";
        event(status);
        notifyStatus("等待恢复",false);
        worker.schedule(()->tick(false),wait,TimeUnit.SECONDS);
    }
    // All JNI lifecycle calls run on one worker, including rapid stop/start.
    private void tick(boolean changed){
        if(stopped||!prefs.getBoolean("wanted",false))return;
        try{
            String now=ips();
            boolean moved=!now.equals(currentIPs);
            if(!active){
                if(!moved && SystemClock.elapsedRealtime()<retryAt)return;
                currentIPs=now;
                JSONObject info=Core.start(config(now));
                active=true;
                misses=0;
                show(info);
                return;
            }
            if(moved){
                currentIPs=now;
                event("网络变化 "+now);
                show(Core.network(now));
            }
            if(changed)return;
            renewLock();
            boolean ok=healthy(local);
            if(stopped)return;
            if(ok){
                if(misses>0||retries>0)event("健康检查恢复正常");
                misses=retries=0;
                String result=pendingRequests>0?"有访问请求，请打开「当前访问」":"HTTP 与 HTTPS 正常";
                if(!result.equals(health))notifyStatus(pendingRequests>0?"有访问请求":"正在共享",false);
                health=result;
            }else{
                event(health="服务检查失败 "+(++misses)+"/3");
                if(Recovery.shouldRestart(misses)){
                    Core.stop();active=false;
                    retry("连续三次无响应");
                }
            }
        }catch(LinkageError error){
            fail("原生组件不可用，请重新安装");
        }catch(Exception error){
            if(stopped)return;
            String reason=String.valueOf(error.getMessage());
            if(active){Core.stop();active=false;}
            if(Recovery.transientError(reason))retry(reason);
            else fail("启动失败，请检查共享设置 · "+reason);
        }
    }
    @Override public synchronized void onDestroy(){
        stopped=true;
        if(monitor!=null)monitor.cancel(false);
        if(network!=null)try{getSystemService(ConnectivityManager.class).unregisterNetworkCallback(network);}catch(RuntimeException ignored){}
        frames.close();
        worker.execute(()->{if(active){Core.stop();active=false;}});
        releaseLocks();
        if(running){
            if(!prefs.getBoolean("wanted",false)&&!status.startsWith("启动失败")&&!status.startsWith("原生"))status="共享已停止";
            event("服务结束");
        }
        local=lan="";
        running=false;
        super.onDestroy();
    }
}
