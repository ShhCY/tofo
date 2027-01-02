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
@Composable fun Home(){
 var on by remember { mutableStateOf(true) }
 var menu by remember { mutableStateOf(false) }
 val i=Icons.Outlined
 Column(Modifier.fillMaxSize().background(bg).systemBarsPadding().verticalScroll(rememberScrollState()).padding(horizontal=20.dp)){
 band(52){
 Canvas(Modifier.size(42.dp,24.dp)){
 scale(size.width/70f,size.height/40f,pivot=androidx.compose.ui.geometry.Offset.Zero){
 drawPath(Path().apply{moveTo(29f,10f);cubicTo(18f,-2f,3f,7f,4f,21f);cubicTo(5f,39f,26f,42f,35f,20f);cubicTo(44f,-2f,65f,2f,66f,19f);cubicTo(67f,33f,52f,42f,41f,30f)},clay,style=Stroke(6f,cap=StrokeCap.Round))
 }}
 Spacer(Modifier.weight(1f))
 Box(Modifier.clickable{menu=true}){icon(i.Settings)}
 }
 band(70){
 icon(i.PhoneAndroid,36)
 Column(Modifier.weight(1f)){label("一加 15  ›",19);label(if(on)"●  运行中" else "已停止",14,if(on)Color(0xff78bd80) else fg)}
 Switch(on,{on=it},colors=SwitchDefaults.colors(checkedThumbColor=Color.White,checkedTrackColor=clay,checkedTrackAlpha=1f,uncheckedTrackColor=Color.Gray))
 }
 line()
 band(48){label(if(on)"https://192.168.1.8:8443" else "服务未启动");Spacer(Modifier.weight(1f));icon(i.ContentCopy,20);label("│",16,Color.Gray);icon(i.QrCode)}
 line()
 Spacer(Modifier.height(15.dp))
 Row(Modifier.fillMaxWidth().height(39.dp).background(if(on)clay else Color.Gray,RoundedCornerShape(9.dp)),horizontalArrangement=Arrangement.Center,verticalAlignment=Alignment.CenterVertically){label("开始来去 ",19,bg);icon(i.NorthEast,19,bg)}
 Spacer(Modifier.height(14.dp))
 Canvas(Modifier.fillMaxWidth().height(39.dp)){
 for(k in 0..1)drawPath(Path().apply{for(j in 0..96){
 val x=size.width*j/96
 val y=size.height*(if(!on) .95f else .39f+.32f*k+.08f*sin(j*.57f+k)+.04f*sin(j*1.72f)-.16f*sin(j*.13f+k)*sin(j*.13f+k))
 if(j==0)moveTo(x,y) else lineTo(x,y)
 }},if(k==0)clay else Color(0xffe0c49c),style=Stroke(1.7.dp.toPx()))
 }
 band(29){Spacer(Modifier.weight(1f));label(if(on)"↑  上传 12.6 MB/s" else "↑  上传 0 MB/s",14);label("  │  ",14,Color.Gray);label(if(on)"↓  下载 3.2 MB/s" else "↓  下载 0 MB/s",14);Spacer(Modifier.weight(1f))}
 Spacer(Modifier.height(10.dp));line()
 band(38){label("存储空间  ›");Spacer(Modifier.weight(1f));label("64%")}
 LinearProgressIndicator(.64f,Modifier.fillMaxWidth().height(7.dp),color=clay,backgroundColor=Color(0xff49423c),strokeCap=StrokeCap.Round)
 band(35){label("已用 328 GB",14);Spacer(Modifier.weight(1f));label("可用 184 GB",14)}
 line()
 val ctx=androidx.compose.ui.platform.LocalContext.current
 val icons=remember { ctx.assets.open("symbols.txt").bufferedReader().useLines { lines -> lines.map { row -> Path().apply { row.split("|").forEach { seg -> seg.split(" ").forEachIndexed { n,xy -> val (x,y)=xy.split(",").map { it.toFloat() }; if(n==0)moveTo(x,y) else lineTo(x,y) } } } }.toList() } }
 listOf("当前访问","资源","所属空间","网络服务","后台运行","运行日志").forEachIndexed{j,s->
 band(43){Canvas(Modifier.size(23.dp)){ scale(size.width/24f,pivot=androidx.compose.ui.geometry.Offset.Zero){drawPath(icons[j],fg,style=Stroke(1.35f,cap=StrokeCap.Round,join=StrokeJoin.Round))} };Spacer(Modifier.width(3.dp));label(s);Spacer(Modifier.weight(1f));label(listOf(if(on)"2" else "0","3","2","","","")[j]);icon(i.ChevronRight,19)}
 line()
 }
 }
 if(menu) AlertDialog(onDismissRequest={menu=false},backgroundColor=bg,text={Column{listOf("外观","语言","应用锁","关于").forEach{label(it);Spacer(Modifier.height(16.dp))}}},confirmButton={TextButton({menu=false}){label("关闭")}})
}
