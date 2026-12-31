package io.tofo.app;

import android.graphics.Bitmap;
import android.media.MediaMetadataRetriever;
import android.util.Base64;
import java.io.*;
import java.util.concurrent.*;

final class VideoFrame {
    private final ExecutorService jobs=Executors.newFixedThreadPool(2);
    void start(){
        for(int i=0;i<2;i++)jobs.execute(()->{
            while(!jobs.isShutdown()){
                String line=Core.thumbnail();
                if(!line.isEmpty())render(line);
            }
        });
    }
    void close(){jobs.shutdownNow();}
    private void render(String line){
        String[] parts=line.split(" ",3);
        if(parts.length!=3)return;
        String duration="0",codec="unknown",image="";
        try(FileInputStream input=new FileInputStream(new String(Base64.decode(parts[2],Base64.NO_WRAP),"UTF-8"));
            MediaMetadataRetriever retriever=new MediaMetadataRetriever()){
            retriever.setDataSource(input.getFD());
            duration=retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION);
            long ms=Long.parseLong(duration);
            String mime=retriever.extractMetadata(MediaMetadataRetriever.METADATA_KEY_MIMETYPE);
            if(mime!=null)codec=mime.replace(" ","");
            Bitmap b=retriever.getScaledFrameAtTime(ms*100,MediaMetadataRetriever.OPTION_CLOSEST_SYNC,448,448);
            if(b==null)b=retriever.getScaledFrameAtTime(-1,MediaMetadataRetriever.OPTION_CLOSEST_SYNC,448,448);
            if(b!=null){
                ByteArrayOutputStream buf=new ByteArrayOutputStream();
                b.compress(Bitmap.CompressFormat.JPEG,82,buf);b.recycle();
                image=Base64.encodeToString(buf.toByteArray(),Base64.NO_WRAP);
            }
        }catch(Exception ignored){}
        Core.frame("FRAME "+parts[1]+" "+duration+" "+codec+" "+image);
    }
}
