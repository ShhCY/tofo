package app.tofo.check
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
class MainActivity:ComponentActivity(){
 override fun onCreate(b:Bundle?){
 super.onCreate(b)
 setContent { Home() }
 }
}
val grey=Color(0xffafa9a4)
val panel=Color(0xff201e1d)
@Composable fun gap(n:Int)=Spacer(Modifier.height(n.dp))
@Composable fun action(s:String,primary:Boolean=false,click:()->Unit){
 Box(Modifier.height(40.dp).background(if(primary)clay else Color(0xff302d2b),RoundedCornerShape(9.dp)).clickable(onClick=click).padding(horizontal=17.dp),contentAlignment=Alignment.Center){label(s,15,if(primary)bg else fg)}
}
@Composable fun Home(){
 val i=Icons.Outlined
 var on by remember{mutableStateOf(true)}
 var page by remember{mutableStateOf(0)}
 var tab by remember{mutableStateOf(0)}
 var menu by remember{mutableStateOf(false)}
 var guest by remember{mutableStateOf(true)}
 var quick by remember{mutableStateOf(true)}
 var trust by remember{mutableStateOf(false)}
 var pending by remember{mutableStateOf(true)}
 val online=remember{mutableStateListOf("台式机","平板电脑")}
 val records=remember{mutableStateListOf("笔记本")}
 var hint by remember{mutableStateOf("")}
 val tabs=listOf("待审批","当前访问","授权记录")
 val ctx=androidx.compose.ui.platform.LocalContext.current
 fun back(){if(menu)menu=false else if(hint!="")hint="" else page--}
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
 Column(Modifier.weight(1f)){label("一加 15  ›",19);label(if(on)"●  运行中" else "已停止",14,if(on)Color(0xff78bd80) else fg)}
 Switch(on,{on=it},colors=SwitchDefaults.colors(checkedThumbColor=Color.White,checkedTrackColor=clay,checkedTrackAlpha=1f,uncheckedTrackColor=Color.Gray))
 }
 line()
 band(48){label(if(on)"https://192.168.1.8:8443" else "服务未启动",14);Spacer(Modifier.weight(1f));icon(i.ContentCopy,20);label("│",16,Color.Gray);icon(i.QrCode)}
 line()
 Spacer(Modifier.height(20.dp))
 Row(Modifier.fillMaxWidth().height(48.dp).background(if(on)clay else Color.Gray,RoundedCornerShape(9.dp)),horizontalArrangement=Arrangement.Center,verticalAlignment=Alignment.CenterVertically){label("开始来去",18,bg)}
 gap(22)
 band(30){label(if(on)"↑  上传 12.6 MB/s" else "↑  上传 0 MB/s",14,clay);Spacer(Modifier.weight(1f));label(if(on)"↓  下载 3.2 MB/s" else "↓  下载 0 MB/s",14,Color(0xffe0c49c))}
 Canvas(Modifier.fillMaxWidth().height(76.dp)){
 for(k in 0..1)drawPath(Path().apply{for(j in 0..96){
 val x=size.width*j/96
 val y=size.height*(if(!on) .95f else .39f+.32f*k+.08f*sin(j*.57f+k)+.04f*sin(j*1.72f)-.16f*sin(j*.13f+k)*sin(j*.13f+k))
 if(j==0)moveTo(x,y) else lineTo(x,y)
 }},if(k==0)clay else Color(0xffe0c49c),style=Stroke(1.7.dp.toPx()))
 }
 gap(8)
 band(44){label("存储空间  ›");Spacer(Modifier.weight(1f));label("64%")}
 LinearProgressIndicator(.64f,Modifier.fillMaxWidth().height(6.dp),color=clay,backgroundColor=Color(0xff49423c),strokeCap=StrokeCap.Round)
 band(38){label("已用 328 GB",14,grey);Spacer(Modifier.weight(1f));label("可用 184 GB",14,grey)}
 gap(14);line();gap(8)
 val icons=remember { ctx.assets.open("symbols.txt").bufferedReader().useLines { lines -> lines.map { row -> Path().apply { row.split("|").forEach { seg -> seg.split(" ").forEachIndexed { n,xy -> val (x,y)=xy.split(",").map { it.toFloat() }; if(n==0)moveTo(x,y) else lineTo(x,y) } } } }.toList() } }
 listOf("访问管理","共享资源","所属空间").forEachIndexed{j,s->
 Row(Modifier.fillMaxWidth().height(68.dp).clickable{if(j==0){page=1;tab=if(pending&&on)0 else 1}else hint=s},verticalAlignment=Alignment.CenterVertically){
 Canvas(Modifier.size(24.dp)){scale(size.width/24f,pivot=androidx.compose.ui.geometry.Offset.Zero){drawPath(icons[j],fg,style=Stroke(1.45f,cap=StrokeCap.Round,join=StrokeJoin.Round))}}
 Spacer(Modifier.width(18.dp))
 Column(Modifier.weight(1f)){label(s);gap(2);label(listOf("${if(on)online.size else 0} 个终端在线","3 个资源共享中","已加入 2 个空间")[j],13,grey)}
 if(j==0&&pending&&on)Box(Modifier.size(21.dp).background(clay,RoundedCornerShape(11.dp)),contentAlignment=Alignment.Center){label("1",13,bg)}
 icon(i.ChevronRight,20,grey)
 }}
 gap(12)
 }else{
 band(64){IconButton({back()}){Icon(i.ArrowBack,"返回",tint=fg)};label(if(page==1)"访问管理" else "访问设置",19);Spacer(Modifier.weight(1f));if(page==1)gear()}
 if(page==2){
 listOf("免账号访问","访问审批","免账号快传").forEachIndexed{j,s->
 val active=j==0||guest
 band(68){label(s,16,if(active)fg else grey);Spacer(Modifier.weight(1f))
 if(j==1)Box(Modifier.clickable(enabled=guest){trust=!trust}){label(if(trust)"允许记住终端  ›" else "每次审批  ›",15,if(active)clay else grey)}
 else Switch(if(j==0)guest else guest&&quick,{if(j==0)guest=it else quick=it},enabled=active,colors=SwitchDefaults.colors(checkedThumbColor=Color.White,checkedTrackColor=clay,checkedTrackAlpha=1f,uncheckedTrackColor=Color.Gray))}
 line()}
 gap(18);label(if(!guest)"仅允许已登录账号访问。" else if(trust)"已批准的终端可被记住，授权可随时撤销。" else "免账号访问和快传均需本机批准。",14,grey)
 }else{
 Row{tabs.forEachIndexed{j,s->Column(Modifier.weight(1f).clickable{tab=j},horizontalAlignment=Alignment.CenterHorizontally){gap(14);label(s,16,if(tab==j)clay else grey);gap(14);Divider(color=if(tab==j)clay else panel,thickness=2.dp)}}}
 gap(22)
 val items=when(tab){0->if(pending&&on)listOf("笔记本电脑") else emptyList();1->if(on)online.toList() else emptyList();else->records.toList()}
 if(items.isEmpty()){gap(68);label(listOf("暂无待审批申请","暂无在线终端","暂无授权记录")[tab],16,grey)}
 items.forEach{s->
 Column(Modifier.fillMaxWidth().background(panel,RoundedCornerShape(15.dp)).padding(18.dp)){
 Row(verticalAlignment=Alignment.CenterVertically){icon(if(s=="平板电脑")i.TabletAndroid else i.Laptop,24);Spacer(Modifier.width(12.dp));label(s,18)}
 gap(14);label(when(s){"平板电脑"->"Android · Chrome    192.168.1.6";"台式机"->"Windows · Edge    192.168.1.5";"笔记本"->"Windows · Edge    192.168.1.9";else->"Windows · Chrome    192.168.1.12"},13,grey)
 gap(6);label(listOf("免账号访问 · 刚刚","免账号访问 · 在线","已授权 · 可撤销")[tab],14,grey);gap(20)
 Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.End){
 if(tab==0){action("拒绝"){pending=false};Spacer(Modifier.width(12.dp));action("允许",true){pending=false;online.add(s);records.add(s);tab=1}}
 else if(tab==1)action("断开"){online.remove(s)} else action("撤销授权"){records.remove(s);online.remove(s)}
 }}
 gap(14)}
 }
 }
 }
 if(menu){
 Box(Modifier.fillMaxSize().background(Color(0x99000000)).clickable{menu=false})
 Column(Modifier.align(Alignment.BottomCenter).fillMaxWidth().background(panel,RoundedCornerShape(topStart=24.dp,topEnd=24.dp)).verticalScroll(rememberScrollState()).padding(horizontal=25.dp)){
 gap(12);Box(Modifier.align(Alignment.CenterHorizontally).size(38.dp,4.dp).background(grey,RoundedCornerShape(3.dp)));gap(14)
 listOf("网络服务","后台运行","外观","语言","应用锁","运行日志","关于").forEachIndexed{j,s->
 if(j==2||j==5){gap(6);line();gap(6)}
 Row(Modifier.fillMaxWidth().height(54.dp).clickable{menu=false;hint=s},verticalAlignment=Alignment.CenterVertically){
 icon(listOf(i.Language,i.MonitorHeart,i.DarkMode,i.Translate,i.Lock,i.Description,i.Info)[j],22);Spacer(Modifier.width(16.dp));label(s);Spacer(Modifier.weight(1f));label(listOf("","","深色","跟随系统","关闭","","")[j],14,grey);icon(i.ChevronRight,20,grey)}
 };gap(20)}
 }
 if(hint!="")AlertDialog(onDismissRequest={hint=""},backgroundColor=panel,text={label("$hint · 二级功能暂未接入")},confirmButton={TextButton({hint=""}){label("关闭")}})
 }
}
