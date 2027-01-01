package io.tofo.app;

import android.app.*;
import android.content.*;
import android.net.Uri;
import android.os.*;
import android.provider.*;
import android.view.*;
import android.widget.*;
import java.io.File;
import java.net.*;
import java.util.*;

public class Main extends Activity {
    LinearLayout panel;
    TextView state, quick;
    Folders folders;
    Button start, open, stop;
    EditText name, port,admin;
    PowerAccess power;
    CheckBox keep;
    Spinner network;
    SharedPreferences prefs;
    String dir, drop;
    final Handler timer = new Handler(Looper.getMainLooper());
    final List<View> controls = new ArrayList<>();
    final ArrayList<String> ips = new ArrayList<>();
    int dp(int n) { return Math.round(getResources().getDisplayMetrics().density*n); }
    <T extends TextView> T add(T view, String text, int size) {
        view.setText(text);
        view.setTextSize(size);
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(-1,-2);
        params.topMargin=dp(9);
        panel.addView(view, params);
        return view;
    }
    EditText field(String label, String value) {
        add(new TextView(this),label,14);
        EditText e=add(new EditText(this),value,16);
        e.setSingleLine();
        controls.add(e);
        return e;
    }
    Button button(String label, View.OnClickListener action) {
        Button b=add(new Button(this),label,15);
        b.setOnClickListener(action);
        return b;
    }
    void message(String text) { Toast.makeText(this,text,Toast.LENGTH_LONG).show(); }
    void addresses() {
        ips.clear();
        try {
            for(NetworkInterface nic: Collections.list(NetworkInterface.getNetworkInterfaces())) {
                for(InetAddress a: Collections.list(nic.getInetAddresses())) {
                    if(a instanceof Inet4Address && (a.isSiteLocalAddress() || a.isLinkLocalAddress())) ips.add(a.getHostAddress());
                }
            }
        } catch(Exception ignored) {}
        ArrayList<String> options=new ArrayList<>(ips);
        options.add(0,"全部局域网地址");
        network.setAdapter(new ArrayAdapter<String>(this,android.R.layout.simple_spinner_dropdown_item,options));
        int selected=options.indexOf(prefs.getString("bind",""));
        if(selected>0)network.setSelection(selected);
    }
    LinearLayout section(String title) {
        LinearLayout parent=panel;
        LinearLayout content=new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(10),0,dp(10),dp(14));
        content.setVisibility(View.GONE);
        Button label=button(title+"    ＋",v->{
            boolean expand=content.getVisibility()!=View.VISIBLE;
            content.setVisibility(expand?View.VISIBLE:View.GONE);
            ((Button)v).setText(title+(expand?"    −":"    ＋"));
        });
        label.setGravity(Gravity.CENTER_VERTICAL|Gravity.START);
        label.setBackgroundColor(0xff202022);
        label.setPadding(dp(16),0,dp(16),0);
        parent.addView(content);
        panel=content;
        return parent;
    }
    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        ScrollView scroll=new ScrollView(this);
        panel=new LinearLayout(this);
        scroll.setBackgroundColor(0xff101011);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setPadding(dp(22),dp(20),dp(22),dp(40));
        scroll.addView(panel);
        setContentView(scroll);
        scroll.setOnApplyWindowInsetsListener((v,i)->{v.setPadding(0,i.getInsets(WindowInsets.Type.systemBars()).top,0,i.getInsets(WindowInsets.Type.systemBars()).bottom);return i;});
        prefs=getSharedPreferences("node",MODE_PRIVATE);
        if(!prefs.contains("mountsBeforeAlpha2") && prefs.contains("mounts"))
            prefs.edit().putString("mountsBeforeAlpha2",prefs.getString("mounts","[]")).commit();
        dir=prefs.getString("dir","");
        drop=prefs.getString("quick","");
        add(new TextView(this),"来去",26).setTextColor(0xffce9665);
        state=add(new TextView(this),"",15);
        state.setTextIsSelectable(true);
        start=button("启动共享",v->startNode());
        start.setBackgroundColor(0xffce9665);
        start.setTextColor(0xff151310);
        open=button("开始来去",v->{
            if(!Share.local.isEmpty())startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse(Share.local)).addCategory(Intent.CATEGORY_BROWSABLE));
        });
        button("当前访问",v->openLocal("access"));
 button("所属空间",v->openLocal("belongs"));
 stop=button("停止共享",v->{
            prefs.edit().putBoolean("wanted",false).commit();
            stopService(new Intent(this,Share.class));
        });
        button("复制局域网地址",v->{
            if(Share.lan.isEmpty())return;
            getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("Tofo",Share.lan));
            message("地址已复制");
        });
        LinearLayout main=section("节点信息");
        add(new TextView(this),Build.MODEL+"  ·  Android "+Build.VERSION.RELEASE,15);
        name=field("节点名称",prefs.getString("name",Build.MODEL));
        panel=main;
        section("资源");
        folders=new Folders(this);
        quick=add(new TextView(this),"",14);
        controls.add(button("选择快传位置",v->pick(2)));
        controls.add(button("恢复默认快传位置",v->{drop="";savePaths();}));
        panel=main;
        section("后台运行");
        keep=add(new CheckBox(this),"熄屏时保持连接（增加耗电）",16);
        keep.setChecked(prefs.getBoolean("keep",true));
        controls.add(keep);
        CheckBox boot=add(new CheckBox(this),"开机解锁后恢复上次共享",16);
        boot.setChecked(prefs.getBoolean("boot",false));
        boot.setOnCheckedChangeListener((b,checked)->prefs.edit().putBoolean("boot",checked).apply());
        power=new PowerAccess(this);
        add(new TextView(this),"一加等机型若熄屏断线，请在应用信息中允许后台活动，检查自启动和电池限制。",14);
        button("系统应用信息",v->startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+getPackageName()))));
        panel=main;
        section("网络服务");
        add(new TextView(this),"网络接口",14);
        network=new Spinner(this);
        panel.addView(network);
        controls.add(network);
        port=field("局域网 HTTPS 端口",prefs.getString("port","8443"));
        port.setInputType(android.text.InputType.TYPE_CLASS_NUMBER);
        admin=field("本机管理端口 · 仅限本机",prefs.getString("admin","8444"));
        admin.setInputType(android.text.InputType.TYPE_CLASS_NUMBER);
        panel=main;
        button("运行日志",v->new AlertDialog.Builder(this).setMessage(prefs.getString("events","暂无日志")).setPositiveButton("关闭",null).show());
        savePaths();
    }
    void savePaths() {
        prefs.edit().putString("dir",dir).putString("quick",drop).apply();

        quick.setText("快传位置　"+(drop.isEmpty()?"应用私有目录，卸载前请另存":drop));
    }
    boolean permission() {
        if(Environment.isExternalStorageManager())return true;
        new AlertDialog.Builder(this).setTitle("需要访问本机文件")
          .setMessage("直接读写所选文件夹需要系统的所有文件访问权限。该权限覆盖范围大于所选目录。仅使用默认快传区可跳过授权。授权后请重新选择目录。")
          .setNegativeButton("取消",null)
          .setPositiveButton("前往设置",(dialog,which)->{
              try {startActivity(new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,Uri.parse("package:"+getPackageName())));}
              catch(Exception ex){message("请在系统设置中授予所有文件访问权限");}
          }).show();
        return false;
    }
    void pick(int code) {
        if(permission())startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE),code);
    }
    @Override protected void onActivityResult(int code,int result,Intent data) {
        super.onActivityResult(code,result,data);
        if(result!=RESULT_OK||data==null||Share.running)return;
        try {
            Uri uri=data.getData();
            if(!"com.android.externalstorage.documents".equals(uri.getAuthority()))throw new Exception();
            String[] parts=DocumentsContract.getTreeDocumentId(uri).split(":",2);
            if(parts.length!=2||parts[1].isEmpty()||!parts[0].matches("[A-Za-z0-9-]+"))throw new Exception();
            File base=parts[0].equalsIgnoreCase("primary")?Environment.getExternalStorageDirectory():new File("/storage",parts[0]);
            File f=new File(base,parts[1]).getCanonicalFile();
            if(!f.getPath().startsWith(base.getCanonicalPath()+"/")||!f.isDirectory()||!f.canRead())throw new Exception();
            if(code==1)folders.edit(-1,f.getPath(),false);
            if(code==2)drop=new File(f,"TofoDrop").getPath();
            savePaths();
        }catch(Exception e){message("请选择本机存储中可读的子目录，暂不支持云盘。");}
    }
    void openLocal(String page){
 if(Share.local.isEmpty()){message("请先启动服务");return;}
 startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse(Share.local+"&page="+page)).addCategory(Intent.CATEGORY_BROWSABLE));
 }
 void startNode() {
        try {
            int p=Integer.parseInt(port.getText().toString()),a=Integer.parseInt(admin.getText().toString());
            if(a<1||p<1||a>65535||p>65535||a==p)throw new NumberFormatException();
        }catch(NumberFormatException e){message("请输入两个不同的端口（1–65535）");return;}
        if((folders.needsStorage()||!drop.isEmpty())&&!permission())return;
        if(Build.VERSION.SDK_INT>=33&&checkSelfPermission("android.permission.POST_NOTIFICATIONS")!=0)
            requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"},4);
        String bind=network.getSelectedItemPosition()>0?network.getSelectedItem().toString():"0.0.0.0";
        prefs.edit().putString("bind",bind).putString("port",port.getText().toString().trim())
            .putString("name",name.getText().toString().trim())
            .putString("admin",admin.getText().toString()).putBoolean("wanted",true)
            .putBoolean("keep",keep.isChecked()).commit();
        try{startForegroundService(new Intent(this,Share.class));}
        catch(RuntimeException e){prefs.edit().putBoolean("wanted",false).apply();message("系统不允许启动共享，请检查权限");}
    }
    final Runnable tick=new Runnable(){public void run(){
        state.setText(Share.status+Share.diagnostics());
        folders.enabled(!Share.running);
        for(View v:controls)v.setEnabled(!Share.running);
        start.setVisibility(Share.running?View.GONE:View.VISIBLE);stop.setVisibility(Share.running?View.VISIBLE:View.GONE);
        open.setEnabled(!Share.local.isEmpty());
        stop.setEnabled(Share.running);
        timer.postDelayed(this,600);
    }};
    @Override public void onResume(){super.onResume();power.update();addresses();tick.run();}
    @Override public void onDestroy(){power.close();super.onDestroy();}
    @Override public void onPause(){timer.removeCallbacks(tick);super.onPause();}
}
