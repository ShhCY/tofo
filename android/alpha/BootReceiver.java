// Adapted from LiteFerry nas/BootReceiver.java, Apache-2.0. See licenses/LiteFerry.txt.
// Wait for unlocked storage and honor explicit stop even when boot startup is enabled.
package io.tofo.app.alpha;

import android.content.*;

public final class BootReceiver extends BroadcastReceiver {
    @Override public void onReceive(Context context, Intent intent) {
        if(intent==null || !Intent.ACTION_BOOT_COMPLETED.equals(intent.getAction()))return;
        SharedPreferences prefs=context.getSharedPreferences("nas_prefs",Context.MODE_PRIVATE);
        if(!prefs.getBoolean("boot",false)||!prefs.getBoolean("wanted",false))return;
        try {
            context.startForegroundService(new Intent(context,NasService.class).setAction("io.tofo.app.alpha.BOOT"));
        } catch(RuntimeException e) {
            NasService.addLog("系统阻止开机启动，请打开应用启动共享");
        }
    }
}
