// Adapted for Tofo Alpha from LiteFerry v5.0.0, Apache-2.0. See ../upstream/NOTICE.
package io.tofo.app.alpha;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.SharedPreferences;
import android.content.pm.ServiceInfo;
import android.net.wifi.WifiManager;
import android.os.BatteryManager;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;


import java.io.File;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.atomic.AtomicLong;

public class NasService extends Service {

    public static final String ACTION_START = "io.tofo.app.alpha.NAS_START";
    public static final String ACTION_START_PREFS = "io.tofo.app.alpha.NAS_START_PREFS";
    public static final String ACTION_STOP = "io.tofo.app.alpha.NAS_STOP";
    public static final String ACTION_REPOST_NOTIF = "io.tofo.app.alpha.NAS_REPOST_NOTIF";

    public static final String EXTRA_PORT = "port";
    public static final String EXTRA_ROOT = "root";
    public static final String EXTRA_AUTH = "auth";
    public static final String EXTRA_USER = "user";
    public static final String EXTRA_PASS = "pass";
    public static final String EXTRA_READONLY = "readonly";
    public static final String EXTRA_AUTO_KA = "auto_ka";

    public static final String EXTRA_EN_HTTP = "en_http";
    public static final String EXTRA_EN_FTP = "en_ftp";
    public static final String EXTRA_PORT_FTP = "port_ftp";
    public static final String EXTRA_EN_FTPS = "en_ftps";
    public static final String EXTRA_PORT_FTPS = "port_ftps";
    public static final String EXTRA_EN_SFTP = "en_sftp";
    public static final String EXTRA_PORT_SFTP = "port_sftp";
    public static final String EXTRA_EN_SMB = "en_smb";
    public static final String EXTRA_PORT_SMB = "port_smb";

    private static final String CHANNEL_ID = "liteferry_nas_channel_v1";
    private static final int NOTIF_ID = 1002;

    public static volatile boolean isRunning = false;
    private static volatile boolean userStopped = false;
    public static volatile boolean activeHttp = false;
    public static volatile int activePort = 8088;
    public static volatile boolean activeFtp = false;
    public static volatile int activeFtpPort = 2121;
    public static volatile boolean activeFtps = false;
    public static volatile int activeFtpsPort = 2122;
    public static volatile boolean activeSftp = false;
    public static volatile int activeSftpPort = 2222;
    public static volatile boolean activeSmb = false;
    public static volatile int activeSmbPort = 4445;
    public static volatile boolean activeReadOnly = false;
    private static volatile String lastSummary = "NAS 服务运行中";

    public static final AtomicLong totalUploadBytes = new AtomicLong(0);
    public static final AtomicLong totalDownloadBytes = new AtomicLong(0);
    public static final List<String> logs = new ArrayList<>();
    public static volatile Runnable stateListener = null;

    static volatile SharedPreferences prefs;
    static volatile long since;
    static volatile NasService current;
    static String locks(){
        NasService service=current;
        if(service==null)return "";
        PowerManager.WakeLock cpu=service.wakeLock;
        WifiManager.WifiLock wifi=service.wifiLock;
        return "\nCPU 锁 "+(cpu!=null&&cpu.isHeld()?"已持有":"未持有")+" · Wi-Fi 锁 "+(wifi!=null&&wifi.isHeld()?"已申请":"未申请");
    }
    private NasHttpServer httpServer;

    private PowerManager.WakeLock wakeLock;
    private WifiManager.WifiLock wifiLock;

    public static synchronized void addLog(String msg) {
        String ts = new SimpleDateFormat("HH:mm:ss", Locale.US).format(new Date());

        if (prefs!=null) {
            String history=ts+" "+msg+"\n"+prefs.getString("events","");
            prefs.edit().putString("events",history.substring(0,Math.min(history.length(),4000))).apply();
        }
        logs.add("[" + ts + "] " + msg);
        if (logs.size() > 100) logs.remove(0);
        notifyListener();
    }

    public static void notifyListener() {
        Runnable l = stateListener;
        if (l != null) l.run();
    }

    public static synchronized void clearLogs() {
        logs.clear();
        notifyListener();
    }

    public static synchronized String getLogsText() {
        if (logs.isEmpty()) return "等待启动...";
        StringBuilder sb = new StringBuilder();
        for (String s : logs) sb.append(s).append('\n');
        return sb.toString();
    }

    public static String getActiveProtocolsSummary() {
        List<String> names = new ArrayList<>();
        if (activeHttp) names.add("HTTP");
        if (activeFtp) names.add("FTP");
        if (activeFtps) names.add("FTPS");
        if (activeSftp) names.add("SFTP");
        if (activeSmb) names.add("SMB2");
        return names.isEmpty() ? "未启用协议" : String.join(" · ", names);
    }

    public static int[] getBatteryInfo(Context ctx) {
        try {
            Intent intent = ctx.registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
            if (intent != null) {
                int level = intent.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
                int scale = intent.getIntExtra(BatteryManager.EXTRA_SCALE, 100);
                int pct = (level >= 0 && scale > 0) ? (level * 100 / scale) : -1;
                int status = intent.getIntExtra(BatteryManager.EXTRA_STATUS, -1);
                int charging = (status == BatteryManager.BATTERY_STATUS_CHARGING || status == BatteryManager.BATTERY_STATUS_FULL) ? 1 : 0;
                int tempTenths = intent.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, 0);
                return new int[]{pct, charging, tempTenths};
            }
        } catch (Throwable ignored) {}
        return new int[]{-1, 0, 0};
    }

    public static Intent buildStartIntentFromPrefs(Context ctx) {
        SharedPreferences prefs = ctx.getSharedPreferences("nas_prefs", Context.MODE_PRIVATE);

        File root = new File(ctx.getFilesDir(),"samples");
        if(!root.isDirectory())root.mkdirs();
        if(!prefs.contains("pass"))prefs.edit().putString("pass",java.util.UUID.randomUUID().toString().substring(0,13)).commit();
        File sample=new File(root,"Tofo.txt");
        if(!sample.exists())try(java.io.FileOutputStream f=new java.io.FileOutputStream(sample)){f.write("Tofo Alpha 1".getBytes("UTF-8"));}catch(java.io.IOException ignored){}
        Intent serviceIntent = new Intent(ctx, NasService.class);
        serviceIntent.setAction(ACTION_START);
        serviceIntent.putExtra(EXTRA_ROOT, root.getAbsolutePath());
        serviceIntent.putExtra(EXTRA_AUTH, true);
        serviceIntent.putExtra(EXTRA_USER, prefs.getString("user", "admin"));
        serviceIntent.putExtra(EXTRA_PASS, prefs.getString("pass", ""));
        serviceIntent.putExtra(EXTRA_READONLY, false);
        serviceIntent.putExtra(EXTRA_AUTO_KA, prefs.getBoolean("auto_ka", true));
        serviceIntent.putExtra(EXTRA_EN_HTTP, prefs.getBoolean("en_http", true));
        serviceIntent.putExtra(EXTRA_PORT, prefs.getInt("port", 8088));
        return serviceIntent;
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        prefs=getSharedPreferences("nas_prefs",0);
        if(!prefs.getBoolean("wanted",false) && (intent==null || !ACTION_STOP.equals(intent.getAction()))){stopSelf();return START_NOT_STICKY;}
        if(intent==null)addLog("系统恢复前台服务");
        if (intent != null && ACTION_STOP.equals(intent.getAction())) {
            userStopped = true;
            addLog("用户停止共享");

            getSharedPreferences("nas_prefs",0).edit().putBoolean("wanted",false).apply();
            stopAllServers();
            stopSelf();
            return START_NOT_STICKY;
        }
        if (intent != null && ACTION_REPOST_NOTIF.equals(intent.getAction())) {
            if (isRunning && !userStopped) {
                startForegroundWithNotif(lastSummary, activeReadOnly);
                return START_STICKY;
            }
            return START_NOT_STICKY;
        }

        if (intent == null || ACTION_START_PREFS.equals(intent.getAction()) || intent.getStringExtra(EXTRA_ROOT) == null) {
            intent = buildStartIntentFromPrefs(this);
        }

        userStopped = false;
        String rootPath = intent.getStringExtra(EXTRA_ROOT);
        File rootDir = new File(rootPath);
        boolean auth = intent.getBooleanExtra(EXTRA_AUTH, false);
        String user = intent.getStringExtra(EXTRA_USER);
        String pass = intent.getStringExtra(EXTRA_PASS);
        boolean readOnly = intent.getBooleanExtra(EXTRA_READONLY, false);
        boolean autoKa = intent.getBooleanExtra(EXTRA_AUTO_KA, true);

        boolean enHttp = intent.getBooleanExtra(EXTRA_EN_HTTP, true);
        int portHttp = intent.getIntExtra(EXTRA_PORT, 8088);
        List<String> names = new ArrayList<>();
        if (enHttp) names.add("HTTP");
        String summary = names.isEmpty() ? "未启用协议" : String.join(" · ", names);
        lastSummary = summary;

        if (!startForegroundWithNotif(summary, readOnly)) {
            stopSelf();
            return START_NOT_STICKY;
        }
        startAllServers(rootDir, auth, user, pass, readOnly, autoKa,
            enHttp,portHttp);
        return START_STICKY;
    }

    private boolean startForegroundWithNotif(String summary, boolean readOnly) {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && nm != null) {
                NotificationChannel ch = new NotificationChannel(
                        CHANNEL_ID, "来去 Alpha NAS 后台服务（静默）", NotificationManager.IMPORTANCE_MIN);
                ch.setSound(null, null);
                ch.enableVibration(false);
                ch.enableLights(false);
                ch.setShowBadge(false);
                ch.setLockscreenVisibility(Notification.VISIBILITY_SECRET);
                nm.createNotificationChannel(ch);
            }

            int piFlags = PendingIntent.FLAG_UPDATE_CURRENT;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) piFlags |= PendingIntent.FLAG_IMMUTABLE;

            PendingIntent openPi = PendingIntent.getActivity(
                    this, 10, new Intent(this, Main.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP), piFlags);
            PendingIntent stopPi = PendingIntent.getService(
                    this, 11, new Intent(this, NasService.class).setAction(ACTION_STOP), piFlags);
            PendingIntent repostPi = PendingIntent.getService(
                    this, 12, new Intent(this, NasService.class).setAction(ACTION_REPOST_NOTIF), piFlags);

            Notification.Builder builder = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
                    ? new Notification.Builder(this, CHANNEL_ID)
                    : new Notification.Builder(this);

            if (Build.VERSION.SDK_INT >= 31) {
                builder.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
            }
            builder.setContentTitle("来去 Alpha · 掌上 NAS 运行中 (" + (readOnly ? "只读" : "读写") + ")")
                    .setContentText("已开启: " + summary)
                    .setSmallIcon(android.R.drawable.stat_sys_upload_done)
                    .setCategory(Notification.CATEGORY_SERVICE)
                    .setPriority(Notification.PRIORITY_MIN)
                    .setShowWhen(false)
                    .setOnlyAlertOnce(true)
                    .setAutoCancel(false)
                    .setOngoing(true)
                    .setContentIntent(openPi)
                    .setDeleteIntent(repostPi)
                    .addAction(android.R.drawable.ic_menu_close_clear_cancel, "停止 NAS", stopPi);

            Notification notif = builder.build();
            notif.flags |= Notification.FLAG_ONGOING_EVENT | Notification.FLAG_NO_CLEAR;

            if (Build.VERSION.SDK_INT >= 29) {
                startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
            } else {
                startForeground(NOTIF_ID, notif);
            }
            return true;
        } catch (Throwable t) {
            addLog("前台服务启动受限: " + t.getMessage());
            return false;
        }
    }

    private void startAllServers(File rootDir, boolean auth, String user, String pass, boolean readOnly, boolean autoKa,
            boolean enHttp,int portHttp) {
        stopAllServers();
        try {
            PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
            if (pm != null) {
                wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "LiteFerry:NasWakeLock");
                wakeLock.setReferenceCounted(false);
                wakeLock.acquire(12 * 60 * 60 * 1000L);
            }
            WifiManager wm = (WifiManager) getApplicationContext().getSystemService(Context.WIFI_SERVICE);
            if (wm != null) {
                int mode = Build.VERSION.SDK_INT >= 29
                        ? WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                        : WifiManager.WIFI_MODE_FULL_HIGH_PERF;
                wifiLock = wm.createWifiLock(mode, "LiteFerry:NasWifiLock");
                wifiLock.setReferenceCounted(false);
                wifiLock.acquire();
            }

            activeReadOnly = readOnly;
            boolean anyStarted = false;

            if (enHttp) {
                try {
                    httpServer = new NasHttpServer(portHttp, rootDir, auth, user, pass, readOnly, NasService::addLog);
                    httpServer.start();
                    activeHttp = true;
                    activePort = portHttp;
                    anyStarted = true;
                } catch (Throwable t) {
                    addLog("HTTP 启动失败: " + t.getMessage());
                }
            }
            if (!anyStarted) {
                addLog("启动失败，请检查 8088 端口是否被占用");
                stopSelf();
                return;
            }

            isRunning = true;

            current=this;since=android.os.SystemClock.elapsedRealtime();
            addLog("共享已启动 · CPU 锁 "+(wakeLock!=null&&wakeLock.isHeld())+" · Wi-Fi 锁 "+(wifiLock!=null&&wifiLock.isHeld()));
            notifyListener();
        } catch (Throwable e) {
            isRunning = false;
            addLog("NAS 服务启动异常: " + e.getMessage());
            stopSelf();
        }
    }

    private void stopAllServers() {
        current=null;
        if (httpServer != null) { httpServer.stop(); httpServer = null; }
        try { if (wakeLock != null && wakeLock.isHeld()) wakeLock.release(); } catch (Throwable ignored) {}
        try { if (wifiLock != null && wifiLock.isHeld()) wifiLock.release(); } catch (Throwable ignored) {}
        wakeLock = null;
        wifiLock = null;

        isRunning = false;
        activeHttp = false;
        activeFtp = false;
        activeFtps = false;
        activeSftp = false;
        activeSmb = false;
        notifyListener();
    }

    @Override
    public void onDestroy() {
        addLog("前台服务结束");
        stopAllServers();
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
