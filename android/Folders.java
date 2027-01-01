package io.tofo.app;

import android.app.*;
import android.widget.*;
import android.os.storage.*;
import org.json.*;
import java.io.File;
import java.util.*;

// System directory access can only be expanded here, never from the Web UI.
final class Folders {
    final Main activity;
    final LinearLayout list;
    JSONArray entries;
    Folders(Main a){
        activity=a;
        try{
            entries=new JSONArray(a.prefs.getString("mounts","[]"));
            if(!a.prefs.contains("mounts")&&!a.dir.isEmpty()){
                entries.put(new JSONObject().put("Dir",a.dir).put("Alias",a.prefs.getString("alias","共享文件"))
                    .put("ReadOnly",a.prefs.getBoolean("ro",false)));
            }
        }catch(JSONException error){entries=new JSONArray();a.message("无法读取共享配置，请重新选择");}
        for(int i=0;i<entries.length();i++){
            JSONObject it=entries.optJSONObject(i);
            if(it!=null&&!it.has("UID"))try{it.put("UID",UUID.randomUUID().toString());}catch(JSONException err){a.message("资源标识保存失败");}
        }
        a.add(new TextView(a),"资源",18);
        list=new LinearLayout(a);
        list.setOrientation(LinearLayout.VERTICAL);
        a.panel.addView(list);
        a.controls.add(a.button("＋ 添加资源",v->select()));
        display();
    }
    void select(){
        if(!activity.permission())return;
        ArrayList<String> labels=new ArrayList<>();
        ArrayList<File> roots=new ArrayList<>();
        labels.add("选择子文件夹");
        for(StorageVolume vol:activity.getSystemService(StorageManager.class).getStorageVolumes()){
            if(vol.getDirectory()!=null){
                labels.add((vol.isPrimary()?"内部存储":vol.getDescription(activity))+"（全部可访问内容）");
                roots.add(vol.getDirectory());
            }
        }
        new AlertDialog.Builder(activity).setTitle("共享范围")
            .setItems(labels.toArray(new String[0]),(d,i)->{
                if(i==0)activity.pick(1);
                else new AlertDialog.Builder(activity).setTitle("共享存储根目录？")
                    .setMessage("授权前请核对资源范围。请先排除私人文件夹。系统受限目录不会开放。")
                    .setNegativeButton("取消",null)
                    .setPositiveButton("设置范围",(x,y)->edit(-1,roots.get(i-1).getAbsolutePath(),true)).show();
            }).show();
    }
    void display(){
        list.removeAllViews();
        for(int i=0;i<entries.length();i++){
            final int index=i;
            JSONObject obj=entries.optJSONObject(i);
            Button b=new Button(activity);
            b.setAllCaps(false);
            b.setText(obj.optString("Alias")+"   "+(obj.optBoolean("Disabled")?"已停用":obj.optBoolean("ReadOnly")?"只读":"可读写")+"\n"+obj.optString("Dir"));
            b.setOnClickListener(v->edit(index,obj.optString("Dir"),false));
            list.addView(b);
        }
        if(entries.length()==0){
            TextView empty=new TextView(activity);
            empty.setText("未开放目录，仅启用快传");
            list.addView(empty);
        }
        activity.prefs.edit().putString("mounts",entries.toString()).apply();
        enabled(!Share.running);
    }
    void enabled(boolean enabled){
        for(int i=0;i<list.getChildCount();i++)list.getChildAt(i).setEnabled(enabled);
    }
    boolean needsStorage(){
        for(int i=0;i<entries.length();i++)if(!entries.optJSONObject(i).optBoolean("Disabled"))return true;
        return false;
    }
    CheckBox option(LinearLayout panel,String label,boolean checked){
        CheckBox c=new CheckBox(activity);c.setText(label);c.setChecked(checked);panel.addView(c);return c;
    }
    void edit(int pos,String dir,boolean root){
        if(Share.running)return;
        JSONObject old=pos<0?new JSONObject():entries.optJSONObject(pos);
        ScrollView scroll=new ScrollView(activity);
        LinearLayout panel=new LinearLayout(activity);panel.setOrientation(LinearLayout.VERTICAL);
        int pad=activity.dp(20);
        panel.setPadding(pad,0,pad,0);scroll.addView(panel);
        TextView path=new TextView(activity);path.setText(dir);panel.addView(path);
        EditText name=new EditText(activity);name.setSingleLine();name.setHint("资源名称");
        name.setText(old.optString("Alias",root?"全部存储":new File(dir).getName()));panel.addView(name);
        CheckBox enabled=option(panel,"启用共享",!old.optBoolean("Disabled"));
        CheckBox ro=option(panel,"只读",old.optBoolean("ReadOnly",true));
        CheckBox index=option(panel,"显示在相册、影音和文档",!old.optBoolean("NoIndex"));
        TextView hint=new TextView(activity);hint.setText("排除目录 · 每行一条相对路径");panel.addView(hint);
        EditText exclude=new EditText(activity);exclude.setMinLines(3);exclude.setHint("例如 DCIM/私人\nDownload/账单");
        JSONArray v=old.optJSONArray("Exclude");
        if(v!=null)for(int i=0;i<v.length();i++)exclude.append(v.optString(i)+"\n");
        panel.addView(exclude);
        AlertDialog.Builder dialog=new AlertDialog.Builder(activity).setTitle(pos<0?"添加资源":"编辑资源")
            .setView(scroll).setNegativeButton("取消",null).setPositiveButton("保存",null);
        if(pos>=0)dialog.setNeutralButton("移除共享",(d,w)->{
            if(!Share.running){entries.remove(pos);display();activity.message("已移除共享，原文件保留");}
        });
        AlertDialog box=dialog.show();
        box.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(view->{
            if(Share.running)return;
            String alias=name.getText().toString().trim();
            if(alias.isEmpty()||alias.contains("/")||alias.startsWith(".")||alias.startsWith("@")){name.setError("请填写有效的名称");return;}
            for(int i=0;i<entries.length();i++){
                JSONObject other=entries.optJSONObject(i);
                if(i==pos||other.optBoolean("Disabled")||!enabled.isChecked())continue;
                String a=other.optString("Dir").toLowerCase(Locale.ROOT)+"/",b=dir.toLowerCase(Locale.ROOT)+"/";
                if(a.startsWith(b)||b.startsWith(a)||alias.equalsIgnoreCase(other.optString("Alias"))){
                    activity.message("启用的目录不能重叠或重名，请先停用冲突目录");return;
                }
            }
            JSONArray paths=new JSONArray();
            for(String s:exclude.getText().toString().split("\n")){
                String trimmed=s.trim();if(trimmed.isEmpty())continue;
                if(trimmed.startsWith("/")||Arrays.asList(trimmed.split("/")).contains("..")){exclude.setError("请填相对路径");return;}
                paths.put(trimmed);
            }
            try{
                JSONObject item=new JSONObject().put("UID",old.optString("UID",UUID.randomUUID().toString())).put("Alias",alias).put("Dir",dir).put("ReadOnly",ro.isChecked())
                    .put("Disabled",!enabled.isChecked()).put("NoIndex",!index.isChecked()).put("Exclude",paths);
                if(pos<0)entries.put(item);else entries.put(pos,item);
                display();box.dismiss();
            }catch(JSONException err){activity.message("保存失败");}
        });
    }
}
