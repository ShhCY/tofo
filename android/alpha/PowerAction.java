package io.tofo.app.alpha;

import android.os.*;
import java.util.concurrent.TimeUnit;

// A short-lived Shizuku UserService. Only two fixed, reversible operations
// on this package. No shell, file paths or commands are accepted from callers.
public final class PowerAction extends Binder {
    static final String TOKEN="io.tofo.app.alpha.PowerAction";
    public PowerAction(){attachInterface(null,TOKEN);}
    @Override protected boolean onTransact(int code,Parcel data,Parcel reply,int flags)throws RemoteException{
        if(code==16777115){System.exit(0);return true;} // Shizuku UserService destroy
        if(code!=1&&code!=2)return super.onTransact(code,data,reply,flags);
        data.enforceInterface(TOKEN);
        int status=-1;
        try{
            java.lang.Process action=new ProcessBuilder("/system/bin/cmd","deviceidle","whitelist",
                code==1?"+io.tofo.app.alpha":"-io.tofo.app.alpha").redirectErrorStream(true).start();
            if(action.waitFor(6,TimeUnit.SECONDS))status=action.exitValue();
            else action.destroyForcibly();
        }catch(Exception ignored){}
        reply.writeNoException();
        reply.writeInt(status);
        return true;
    }
}
