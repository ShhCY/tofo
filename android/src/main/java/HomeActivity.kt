package io.tofo.app
import android.content.*
import android.os.Build
import android.os.Environment
import android.net.Uri
import org.json.*
import kotlinx.coroutines.*
import java.util.Locale
import android.app.AlertDialog as Dialog

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.graphics.*
import androidx.compose.ui.graphics.drawscope.*
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.*
import androidx.compose.ui.text.font.FontWeight
import kotlin.math.sin

val clay=Color(0xffce9665)
val fg=Color(0xfff4f1ed)
val bg=Color(0xff0c0b0b)
@Composable fun label(s:String,n:Int=16,c:Color=fg)=Text(s,color=c,fontSize=n.sp,fontWeight=if(n>17) FontWeight.Medium else FontWeight.Normal)
@Composable fun icon(v:ImageVector,n:Int=23,c:Color=fg)=Icon(v,null,Modifier.size(n.dp),tint=c)
@Composable fun line()=Divider(color=Color(0xff413d39))
@Composable fun band(h:Int,body:@Composable RowScope.()->Unit){
 Row(Modifier.fillMaxWidth().height(h.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(10.dp),content=body)
}


fun JSONObject.entries()=keys().asSequence().toList().sorted()
fun JSONObject.obj(key:String)=optJSONObject(key)?:JSONObject()
fun bytes(n:Long)=android.text.format.Formatter.formatFileSize(AppRef.app,n)
object AppRef {lateinit var app:Context}
class HomeActivity: ComponentActivity(){
 val prefs by lazy{getSharedPreferences("node",0)}
 var locked by mutableStateOf(false)
 var confirming=false
 var uiForeground by mutableStateOf(false)
 override fun onStart(){super.onStart();uiForeground=true}
 fun toast(s:String){android.widget.Toast.makeText(this,s,android.widget.Toast.LENGTH_LONG).show()}
 fun cmd(op:String,id:String="",mode:String="",res:String="",remember:Boolean=false):JSONObject{
 return Core.command(JSONObject().put("Op",op).put("ID",id).put("Mode",mode).put("Resources",res).put("Remember",if(remember)"yes" else "no").toString())
 }
 fun prompt(title:String,msg:String,ok:()->Unit){
 Dialog.Builder(this).setTitle(title).setMessage(msg).setNegativeButton("取消",null).setPositiveButton("确认"){_,_->ok()}.show()
 }
 fun open(bind:Boolean=false){
 try{
 val lan=Share.lan.ifBlank{"https://127.0.0.1:"+prefs.getString("port","8443")}
 if(!Share.running){toast("请先启动服务");return}
 val uri=lan+if(bind)"#bind="+cmd("bind").getString("Token") else ""
 startActivity(Intent(Intent.ACTION_VIEW,Uri.parse(uri)))
 }catch(e:Exception){toast(e.message?:"无法打开浏览器")}
 }
 fun switch(on:Boolean){
 if(!on){prefs.edit().putBoolean("wanted",false).commit();stopService(Intent(this,Share::class.java));return}
 val dirs=JSONArray(prefs.getString("mounts","[]"))
 if(((0 until dirs.length()).any{!dirs.getJSONObject(it).optBoolean("Disabled")}||!prefs.getString("quick","").isNullOrEmpty())&&!Environment.isExternalStorageManager()){
 startActivity(Intent(android.provider.Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,Uri.parse("package:"+packageName)));return}
 if(Build.VERSION.SDK_INT>=33&&checkSelfPermission("android.permission.POST_NOTIFICATIONS")!=0)requestPermissions(arrayOf("android.permission.POST_NOTIFICATIONS"),4)
 prefs.edit().putBoolean("wanted",true).commit()
 try{startForegroundService(Intent(this,Share::class.java))}catch(e:Exception){prefs.edit().putBoolean("wanted",false).apply();toast("系统阻止启动")}
 }
 fun unlock(change:Boolean=false){
 val km=getSystemService(android.app.KeyguardManager::class.java)
 val intent=km.createConfirmDeviceCredentialIntent("来去","验证本机身份")
 if(intent==null){toast("请先配置系统锁屏凭据");return}
 confirming=true
 startActivityForResult(intent,if(change)101 else 100)
 }
 override fun onActivityResult(code:Int,result:Int,data:Intent?){
 super.onActivityResult(code,result,data)
 confirming=false
 if(result==RESULT_OK&&code in 100..101){
 if(code==101)prefs.edit().putBoolean("lock",!prefs.getBoolean("lock",false)).apply()
 locked=false
 }}
 override fun onStop(){uiForeground=false;super.onStop();if(!confirming&&prefs.getBoolean("lock",false))locked=true}
 override fun onCreate(b:Bundle?){
 super.onCreate(b);AppRef.app=applicationContext
 window.addFlags(android.view.WindowManager.LayoutParams.FLAG_SECURE)
 if(!prefs.contains("mounts")&&!prefs.getString("dir","").isNullOrBlank()){
 prefs.edit().putString("mounts",JSONArray().put(JSONObject().put("Dir",prefs.getString("dir","")).put("Alias",prefs.getString("alias","共享文件")).put("UID",java.util.UUID.randomUUID().toString()).put("ReadOnly",prefs.getBoolean("ro",false))).toString()).commit()}
 locked=prefs.getBoolean("lock",false)
 setContent{if(locked)Box(Modifier.fillMaxSize().background(bg),contentAlignment=Alignment.Center){action("解锁来去",true){unlock()}}else Home()}
 }
 fun qr(){
 if(Share.lan.isBlank()){toast("暂无局域网地址");return}
 val m=com.google.zxing.qrcode.QRCodeWriter().encode(Share.lan,com.google.zxing.BarcodeFormat.QR_CODE,640,640)
 val bmp=android.graphics.Bitmap.createBitmap(640,640,android.graphics.Bitmap.Config.ARGB_8888)
 for(x in 0..639)for(y in 0..639)bmp.setPixel(x,y,if(m.get(x,y)) android.graphics.Color.BLACK else android.graphics.Color.WHITE)
 Dialog.Builder(this).setView(android.widget.ImageView(this).apply{setImageBitmap(bmp)}).show()
 }
}

val grey=Color(0xffafa9a4)
val panel=Color(0xff201e1d)
@Composable fun gap(n:Int)=Spacer(Modifier.height(n.dp))
@Composable fun action(s:String,primary:Boolean=false,click:()->Unit){
 Box(Modifier.height(40.dp).background(if(primary)clay else Color(0xff302d2b),RoundedCornerShape(9.dp)).clickable(onClick=click).padding(horizontal=17.dp),contentAlignment=Alignment.Center){label(s,15,if(primary)bg else fg)}
}

@Composable fun Home(){
 val ctx=androidx.compose.ui.platform.LocalContext.current as HomeActivity
 val i=Icons.Outlined
 var menu by remember{mutableStateOf(false)}
 var page by remember{mutableStateOf(0)}
 var tab by remember{mutableStateOf(0)}
 var hint by remember{mutableStateOf("")}
 var info by remember{mutableStateOf(JSONObject())}
 var on by remember{mutableStateOf(false)}
 var status by remember{mutableStateOf("")}
 var addr by remember{mutableStateOf("")}
 var mounts by remember{mutableStateOf(0)}
 val speed=remember{mutableStateListOf<Pair<Long,Long>>()}
 val prefs=ctx.prefs
 LaunchedEffect(ctx.uiForeground){
 if(!ctx.uiForeground)return@LaunchedEffect
 var a=0L;var b=0L
 while(isActive){
 on=Share.running;addr=Share.lan;status=Share.status
 val dirs=JSONArray(prefs.getString("mounts","[]"))
 mounts=(0 until dirs.length()).count{!dirs.getJSONObject(it).optBoolean("Disabled")}
 info=withContext(Dispatchers.IO){runCatching{ctx.cmd("list")}.getOrDefault(JSONObject())}
 val x=info.optLong("Tx");val y=info.optLong("Rx")
 speed.add(if(a==0L&&b==0L)0L to 0L else maxOf(0L,x-a) to maxOf(0L,y-b));if(speed.size>60)speed.removeAt(0)
 a=x;b=y;delay(1000)
 }}
 fun submit(op:String,id:String="",mode:String="",res:String="",remember:Boolean=false):Boolean{
 try{ctx.cmd(op,id,mode,res,remember);info=ctx.cmd("list");return true}catch(e:Exception){ctx.toast(e.message?:"请求失败");return false}}
 val guest=info.optBoolean("Guest")
 val quick=info.optBoolean("Quick")
 val trust=info.optBoolean("Remember")
 val queue=info.optJSONArray("Pending")?:JSONArray()
 val pending=queue.length()>0
 val online=info.obj("Online")
 val records=info.obj("Active")
 val spaces=info.obj("Spaces")
 val tabs=listOf("待审批","当前访问","授权记录")
 fun settings(s:String){when(s){
 "应用锁"->ctx.unlock(true)
 "共享资源","网络服务","后台运行"->ctx.startActivity(Intent(ctx,Main::class.java).putExtra("page",s))
 "所属空间"->page=3
 "运行日志"->hint=prefs.getString("events","暂无日志")?:"暂无日志"
 "关于"->hint="来去 · v0.7.0-alpha.3"
 "外观"->hint="陶土橙 · 深色"
 "语言"->hint="简体中文"
 }}

 val icons=remember { ctx.assets.open("symbols.txt").bufferedReader().useLines { lines -> lines.map { row -> Path().apply { row.split("|").forEach { seg -> seg.split(" ").forEachIndexed { n,xy -> val (x,y)=xy.split(",").map { it.toFloat() }; if(n==0)moveTo(x,y) else lineTo(x,y) } } } }.toList() } }

 fun back(){if(menu)menu=false else if(hint!="")hint="" else if(page==3)page=0 else page--}
 androidx.activity.compose.BackHandler(enabled=page>0||menu||hint!=""){back()}
@Composable fun gear(){
 IconButton(onClick={if(page==0)menu=true else page=2}){Icon(i.Settings,if(page==0)"设置" else "访问设置",tint=fg)}
 }
 Box(Modifier.fillMaxSize().background(bg).systemBarsPadding()){
 Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal=24.dp)){
 if(page==0){
 band(52){
 Canvas(Modifier.size(42.dp,24.dp)){
 scale(size.width/70f,size.height/40f,pivot=androidx.compose.ui.geometry.Offset.Zero){
 drawPath(Path().apply{moveTo(29f,10f);cubicTo(18f,-2f,3f,7f,4f,21f);cubicTo(5f,39f,26f,42f,35f,20f);cubicTo(44f,-2f,65f,2f,66f,19f);cubicTo(67f,33f,52f,42f,41f,30f)},clay,style=Stroke(6f,cap=StrokeCap.Round))
 }}
 Spacer(Modifier.weight(1f))
 gear()
 }
 band(70){
 icon(i.PhoneAndroid,36)
 Column(Modifier.weight(1f)){Box(Modifier.clickable{settings("网络服务")}){label((prefs.getString("name",Build.MODEL)?:Build.MODEL).take(13)+" ›",18)};label(if(on&&addr.isNotEmpty())"●  运行中" else status.take(18),14,if(on)Color(0xff78bd80) else fg)}
 Switch(on,{ctx.switch(it)},colors=SwitchDefaults.colors(checkedThumbColor=Color.White,checkedTrackColor=clay,checkedTrackAlpha=1f,uncheckedTrackColor=Color.Gray))
 }


 line()
 band(50){Box(Modifier.weight(1f).clickable{ctx.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Tofo",addr));ctx.toast("地址已复制")}){label(addr.ifEmpty{if(on)"等待局域网" else "服务未启动"},14)}
 Box(Modifier.clickable{ctx.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Tofo",addr));ctx.toast("地址已复制")}){icon(i.ContentCopy,20)}
 IconButton({ctx.qr()}){icon(i.QrCode)}}
 line();gap(20)
 Row(Modifier.fillMaxWidth().height(48.dp).background(if(on)clay else Color.Gray,RoundedCornerShape(9.dp)).clickable{ctx.open()},horizontalArrangement=Arrangement.Center,verticalAlignment=Alignment.CenterVertically){label("开始来去",18,bg)}
 gap(22)
 val last=speed.lastOrNull()?:(0L to 0L)
 band(30){label("↑ 上传 "+bytes(last.first)+"/s",13,clay);Spacer(Modifier.weight(1f));label("↓ 下载 "+bytes(last.second)+"/s",13,grey)}
 Canvas(Modifier.fillMaxWidth().height(76.dp)){
 val peak=maxOf(1024L,speed.maxOfOrNull{maxOf(it.first,it.second)}?:0L)
 repeat(2){k->val p=Path();var previous=0f
 for(j in 0..59){
 val v=speed.getOrNull(j+speed.size-60)
 val y=size.height*(.93f-.84f*((if(k==0)v?.first else v?.second)?:0L).toFloat()/peak)
 val x=size.width*j/59;val mid=x-size.width/118
 if(j==0)p.moveTo(0f,y) else p.cubicTo(mid,previous,mid,y,x,y)
 previous=y}
 drawPath(p,if(k==0)clay else grey,style=Stroke(1.6.dp.toPx()))}}
 val disk=Environment.getExternalStorageDirectory()
 val total=maxOf(1L,disk.totalSpace);val free=disk.usableSpace;val used=1f-free.toFloat()/total
 gap(8);band(44){label("存储空间");Spacer(Modifier.weight(1f));label("${(used*100).toInt()}%")}
 LinearProgressIndicator(used,Modifier.fillMaxWidth().height(6.dp),color=clay,backgroundColor=panel,strokeCap=StrokeCap.Round)
 band(38){label("已用 "+bytes(total-free),14,grey);Spacer(Modifier.weight(1f));label("可用 "+bytes(free),14,grey)}

 gap(14);line();gap(8)
 listOf("访问管理","共享资源","所属空间").forEachIndexed{j,s->
 Row(Modifier.fillMaxWidth().height(68.dp).clickable{if(j==0){page=1;tab=if(pending&&on)0 else 1}else settings(s)},verticalAlignment=Alignment.CenterVertically){
 Canvas(Modifier.size(24.dp)){scale(size.width/24f,pivot=androidx.compose.ui.geometry.Offset.Zero){drawPath(icons[j],fg,style=Stroke(1.45f,cap=StrokeCap.Round,join=StrokeJoin.Round))}}
 Spacer(Modifier.width(18.dp))
 Column(Modifier.weight(1f)){label(s);gap(2);label(listOf("${if(on)online.length() else 0} 个终端在线","$mounts 个资源共享中","已加入 ${spaces.length()} 个空间")[j],13,grey)}
 if(j==0&&pending&&on)Box(Modifier.size(21.dp).background(clay,RoundedCornerShape(11.dp)),contentAlignment=Alignment.Center){label(queue.length().toString(),13,bg)}
 icon(i.ChevronRight,20,grey)
 }}
 gap(12)
 }else{
 band(64){IconButton({back()}){Icon(i.ArrowBack,"返回",tint=fg)};label(listOf("","访问管理","访问设置","所属空间")[page],19);Spacer(Modifier.weight(1f));if(page==1)gear()}

if(!on){gap(30);label("请先启动服务",16,grey)}else if(page==3){
 if(info.optBoolean("Migration"))action("确认迁移并清除旧配对"){ctx.prompt("确认迁移","旧配对不会恢复，请重新授权资源。"){submit("migrate")}}
 if(!info.optBoolean("Bound"))action("关联账号",true){ctx.prompt("关联账号","请在打开的浏览器中登录，5 分钟内关联此节点。"){ctx.open(true)}}else label("已关联我的空间",16,clay)
 spaces.entries().forEach{id->val room=spaces.obj(id)
 band(62){label(room.optString("Name"));Spacer(Modifier.weight(1f));action(if(room.optBoolean("Paused"))"恢复" else "暂停"){submit("space",id)};action("退出"){ctx.prompt("退出空间","本机文件将保留"){submit("space",id,"leave")}}}}
 }else 
 if(page==2){
 listOf("免账号访问","访问审批","免账号快传").forEachIndexed{j,s->
 val active=j==0||guest
 band(68){label(s,16,if(active)fg else grey);Spacer(Modifier.weight(1f))
 if(j==1)Box(Modifier.clickable(enabled=guest){submit("policy","remember",if(trust)"off" else "on")}){label(if(trust)"允许记住终端  ›" else "每次审批  ›",15,if(active)clay else grey)}
 else Switch(if(j==0)guest else guest&&quick,{submit("policy",if(j==0)"guest" else "quick",if(it)"on" else "off")},enabled=active,colors=SwitchDefaults.colors(checkedThumbColor=Color.White,checkedTrackColor=clay,checkedTrackAlpha=1f,uncheckedTrackColor=Color.Gray))}
 line()}
 gap(18);label(if(!guest)"仅允许已登录账号访问。" else if(trust)"已批准的终端可被记住，授权可随时撤销。" else "免账号访问和快传均需本机批准。",14,grey)
 }else{
 Row{tabs.forEachIndexed{j,s->Column(Modifier.weight(1f).clickable{tab=j},horizontalAlignment=Alignment.CenterHorizontally){gap(14);label(s,16,if(tab==j)clay else grey);gap(14);Divider(color=if(tab==j)clay else panel,thickness=2.dp)}}}
 gap(22)


 val requests=(0 until queue.length()).map{queue.getJSONObject(it)}.associateBy{it.getString("ID")}
 val items=when(tab){0->requests.keys.toList();1->online.entries();else->records.entries()}
 if(items.isEmpty()){gap(68);label(listOf("暂无待审批申请","暂无在线终端","暂无授权记录")[tab],16,grey)}
 items.forEach{id->key(id){
 val entry=requests[id]?:records.obj(id)
 val desc=if(tab==1)online.optString(id) else entry.optString("Name")
 Column(Modifier.fillMaxWidth().background(panel,RoundedCornerShape(15.dp)).padding(18.dp)){
 label(desc.substringBefore(" · ").take(64),18)
 gap(8);label(desc.substringAfter(" · ","账号终端").take(120),13,grey)
 if(tab==0){
 gap(10);label("核对码  "+entry.optString("Code"),18,clay)
 val resources=info.obj("Resources")
 val picked=remember{mutableStateListOf<String>()}
 var write by remember{mutableStateOf(false)}
 var save by remember{mutableStateOf(false)}
 resources.entries().forEach{r->band(44){Checkbox(r in picked,{if(it)picked.add(r)else picked.remove(r)},colors=CheckboxDefaults.colors(checkedColor=clay,uncheckedColor=grey));label(resources.optString(r))}}
 if(picked.isNotEmpty())band(46){Checkbox(write,{write=it},colors=CheckboxDefaults.colors(checkedColor=clay,uncheckedColor=grey));label("允许写入可写资源")}
 if(quick)label("包含快传区的上传和下载",13,grey)
 if(trust)band(46){Checkbox(save,{save=it},colors=CheckboxDefaults.colors(checkedColor=clay,uncheckedColor=grey));label("记住终端 30 天")}
 gap(18)
 Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.End){
 action("拒绝"){submit("reject",id)};Spacer(Modifier.width(12.dp));action("允许",true){if(submit("approve",id,if(write)"write" else "read",picked.joinToString(","),save))tab=1}}
 }else{
 gap(12)
 if(tab==2)label("有效至 "+java.text.DateFormat.getDateTimeInstance().format(java.util.Date(entry.optLong("Until")*1000)),13,grey)
 gap(10)
 action(if(tab==1)"断开" else "撤销授权"){submit(if(tab==1)"end" else "disconnect",id)}
 }
 };gap(14)
 }}

 }
 }
 }
 if(menu){
 Box(Modifier.fillMaxSize().background(Color(0x99000000)).clickable{menu=false})
 Column(Modifier.align(Alignment.BottomCenter).fillMaxWidth().background(panel,RoundedCornerShape(topStart=24.dp,topEnd=24.dp)).verticalScroll(rememberScrollState()).padding(horizontal=25.dp)){
 gap(12);Box(Modifier.align(Alignment.CenterHorizontally).size(38.dp,4.dp).background(grey,RoundedCornerShape(3.dp)));gap(14)
 listOf("网络服务","后台运行","外观","语言","应用锁","运行日志","关于").forEachIndexed{j,s->
 if(j==2||j==5){gap(6);line();gap(6)}
 Row(Modifier.fillMaxWidth().height(54.dp).clickable{menu=false;settings(s)},verticalAlignment=Alignment.CenterVertically){
 Canvas(Modifier.size(24.dp)){scale(size.width/24f,pivot=androidx.compose.ui.geometry.Offset.Zero){drawPath(icons[j+3],fg,style=Stroke(1.45f,cap=StrokeCap.Round,join=StrokeJoin.Round))}};Spacer(Modifier.width(16.dp));label(s);Spacer(Modifier.weight(1f));label(listOf("","","深色","简体中文",if(prefs.getBoolean("lock",false))"开启" else "关闭","","")[j],14,grey);icon(i.ChevronRight,20,grey)}
 };gap(20)}
 }
 if(hint!="")AlertDialog(onDismissRequest={hint=""},backgroundColor=panel,text={Column(Modifier.verticalScroll(rememberScrollState())){label(hint,14)}},confirmButton={TextButton({hint=""}){label("关闭")}})
 }
}

