package io.tofo.app.alpha;

import android.app.*;
import android.os.*;
import android.widget.*;
import android.content.*;
import android.view.*;
import android.net.Uri;
import java.util.*;

public class Main extends Activity {
    final Handler timer=new Handler(Looper.getMainLooper());
    LinearLayout panel;
    SharedPreferences prefs;
    TextView status,login;
    Button toggle;
    PowerAccess power;
    void message(String s){Toast.makeText(this,s,Toast.LENGTH_LONG).show();}
    <T extends TextView> T add(T v,String text,int size){
        v.setText(text);v.setTextSize(size);v.setAllCaps(false);
        LinearLayout.LayoutParams p=new LinearLayout.LayoutParams(-1,-2);
        p.topMargin=(int)(getResources().getDisplayMetrics().density*10);
        panel.addView(v,p);return v;
    }
    Button button(String name,View.OnClickListener cb){
        Button b=add(new Button(this),name,16);b.setOnClickListener(cb);return b;
    }
    String diagnostics(){
        String exit="";
        try{
            for(ApplicationExitInfo e:getSystemService(ActivityManager.class).getHistoricalProcessExitReasons(null,0,3))
                exit+="\n"+new Date(e.getTimestamp())+" · 系统退出原因 "+e.getReason()+" / "+e.getStatus();
        }catch(RuntimeException ignored){}
        return "Tofo Alpha 1 · Android "+Build.VERSION.RELEASE+" · "+Build.MODEL+"\n"+summary()
            +"\n电池豁免 "+power.exempt()+"\n"+prefs.getString("events","暂无记录")+exit;
    }
    String summary(){
        long t=(SystemClock.elapsedRealtime()-NasService.since)/1000;
        return (NasService.isRunning?String.format(Locale.US,"运行中   %02d:%02d:%02d",t/3600,t/60%60,t%60):"共享已停止")
            +"\n最近访问   "+(NasHttpServer.last==0?"暂无":android.text.format.DateFormat.format("MM-dd HH:mm:ss",NasHttpServer.last))+NasService.locks();
    }
    final Runnable update=new Runnable(){public void run(){
        boolean on=NasService.isRunning;
        status.setText(summary());
        toggle.setText(on?"停止共享":"启动共享");
        List<String> addresses=new ArrayList<>();
        if(on)for(String ip:NetworkUtils.getLanIpAddresses(Main.this))addresses.add("http://"+ip+":8088");
        login.setText(on?(addresses.isEmpty()?"等待局域网":String.join("\n",addresses))+"\n用户名   admin\n口令   "+prefs.getString("pass",""):"使用浏览器访问手机的 HTTP 8088 端口");
        timer.postDelayed(this,2000);
    }};
    public void onCreate(Bundle saved){
        super.onCreate(saved);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        prefs=getSharedPreferences("nas_prefs",0);
        ScrollView scroll=new ScrollView(this);panel=new LinearLayout(this);
        int pad=(int)(24*getResources().getDisplayMetrics().density);
        panel.setPadding(pad,pad,pad,pad);panel.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(panel);setContentView(scroll);
        add(new TextView(this),"来去 Alpha",27).setTextColor(0xffc2410c);
        status=add(new TextView(this),"",18);
        toggle=button("启动共享",v->{
            try{
                if(NasService.isRunning){
                    startService(new Intent(this,NasService.class).setAction(NasService.ACTION_STOP));
                }else{
                    prefs.edit().putBoolean("wanted",true).remove("pass").commit();
                    startForegroundService(NasService.buildStartIntentFromPrefs(this));
                }
            }catch(RuntimeException ex){message("系统限制了服务启动");}
        });
        toggle.setBackgroundColor(0xffc2410c);toggle.setTextColor(0xffffffff);
        login=add(new TextView(this),"",17);login.setTextIsSelectable(true);
        add(new TextView(this),"仅共享独立测试目录。HTTP 不加密，请在可信网络使用非敏感文件。卸载测试版会删除这些文件。",14);
        button("打开本机测试页",v->{
            if(NasService.isRunning)startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse("http://127.0.0.1:8088/")));
            else message("请先启动共享");
        });
        button("运行日志与诊断",v->{
            String log=diagnostics().replaceAll("/[^ \n]+","[路径]");
            new AlertDialog.Builder(this).setTitle("运行诊断").setMessage(log).setNegativeButton("关闭",null)
                .setPositiveButton("复制诊断信息",(d,i)->getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("Tofo",log))).show();
        });
        CheckBox boot=add(new CheckBox(this),"开机后恢复上次共享",16);
        boot.setChecked(prefs.getBoolean("boot",false));
        boot.setOnCheckedChangeListener((b,on)->prefs.edit().putBoolean("boot",on).apply());
        power=new PowerAccess(this);
        button("系统应用信息",v->startActivity(new Intent(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+getPackageName()))));
        if(Build.VERSION.SDK_INT>=33&&checkSelfPermission("android.permission.POST_NOTIFICATIONS")!=0)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"},4);
    }
    public void onResume(){super.onResume();power.update();update.run();}
    public void onPause(){timer.removeCallbacks(update);super.onPause();}
    public void onDestroy(){power.close();super.onDestroy();}
}
