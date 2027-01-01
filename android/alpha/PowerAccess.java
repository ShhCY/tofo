package io.tofo.app.alpha;

import android.app.AlertDialog;
import android.content.*;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.*;
import android.provider.Settings;
import android.widget.Button;
import rikka.shizuku.Shizuku;

final class PowerAccess implements ServiceConnection {
    final Main activity;
    final Button battery, advanced;
    private final Shizuku.UserServiceArgs args;
    private final Shizuku.OnRequestPermissionResultListener result;
    private boolean bound, closed;
    private boolean enable;
    private static final int REQUEST=31;

    PowerAccess(Main a){
        activity=a;
        battery=a.button("电池优化",v->openBattery());
        advanced=a.button("Shizuku 增强保活",v->confirm());
        args=new Shizuku.UserServiceArgs(new ComponentName(a,PowerAction.class))
            .processNameSuffix("power").daemon(false).version(4);
        result=(code,grant)->{
            if(code!=REQUEST||closed)return;
            if(grant==PackageManager.PERMISSION_GRANTED)connect();
            else a.message("未授权，继续使用标准保活");
        };
        Shizuku.addRequestPermissionResultListener(result);
    }
    boolean exempt(){
        return activity.getSystemService(PowerManager.class).isIgnoringBatteryOptimizations(activity.getPackageName());
    }
    void update(){
        battery.setText(exempt()?"已允许后台耗电 · 管理":"允许后台耗电");
        advanced.setText(exempt()?"Shizuku · 移除电池豁免":"Shizuku · 申请电池豁免");
    }
    private void openBattery(){
        try{
            if(exempt())activity.startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
            else activity.startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,Uri.parse("package:"+activity.getPackageName())));
        }catch(RuntimeException e){activity.message("请在系统应用信息中手动允许后台运行");}
    }
    private void confirm(){
        enable=!exempt();
        new AlertDialog.Builder(activity).setTitle(enable?"通过 Shizuku 申请电池豁免？":"移除来去的电池豁免？")
            .setMessage("仅调整来去的系统电池优化白名单。Shizuku 需要额外授权，可在其管理器中撤销权限。"+
                (enable?"豁免后可能增加耗电。":"移除后系统可能限制熄屏连接。"))
            .setNegativeButton("取消",null).setPositiveButton("继续",(d,i)->request()).show();
    }
    private void request(){
        try{
            if(!Shizuku.pingBinder()){activity.message("请先启动 Shizuku，或使用系统电池设置");return;}
            if(Shizuku.checkSelfPermission()==PackageManager.PERMISSION_GRANTED)connect();
            else Shizuku.requestPermission(REQUEST);
        }catch(RuntimeException e){activity.message("Shizuku 暂不可用");}
    }
    private final Runnable timeout=this::timedOut;
    private void timedOut(){if(bound){disconnect();activity.message("Shizuku 操作超时，请检查系统电池设置");}}
    private void connect(){
        if(bound||closed)return;
        try{
            bound=true;
            advanced.setEnabled(false);
            activity.timer.postDelayed(timeout,15000);
            Shizuku.bindUserService(args,this);
        }catch(RuntimeException e){disconnect();activity.message("无法启动 Shizuku 服务");}
    }
    private void disconnect(){
        activity.timer.removeCallbacks(timeout);
        if(bound)try{Shizuku.unbindUserService(args,this,true);}catch(RuntimeException ignored){}
        bound=false;
        advanced.setEnabled(true);
    }
    void close(){
        closed=true;
        Shizuku.removeRequestPermissionResultListener(result);
        disconnect();
    }
    @Override public void onServiceDisconnected(ComponentName name){disconnect();}
    @Override public void onServiceConnected(ComponentName name, IBinder binder){
        if(closed||!bound)return;
        final boolean add=enable;
        new Thread(()->{
            Parcel data=Parcel.obtain(),reply=Parcel.obtain();
            boolean ok=false;
            try{
                data.writeInterfaceToken(PowerAction.TOKEN);
                if(binder.transact(add?1:2,data,reply,0)){
                    reply.readException();
                    ok=reply.readInt()==0;
                }
            }catch(Exception ignored){}finally{data.recycle();reply.recycle();}
            final boolean success=ok;
            activity.runOnUiThread(()->{
                if(closed||!bound)return;
                disconnect();update();
                activity.message(success&&exempt()==add?"电池优化设置已更新":"请在系统设置中核对电池优化状态");
            });
        },"TofoPower").start();
    }
}
