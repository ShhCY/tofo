package io.tofo.app;

final class Recovery {
    static int delay(int attempt){return Math.min(60,2<<Math.min(5,attempt));}
    static boolean shouldRestart(int misses){return misses>=3;}
    static boolean transientError(String error){
        return error.contains("监听失败")||error.contains("端口不可用")||error.contains("请选择本机局域网地址")
            ||error.contains("no such file or directory")||error.contains("device or resource busy");
    }
}
