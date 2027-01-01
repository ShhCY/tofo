// Adapted for Tofo Alpha from LiteFerry v5.0.0, Apache-2.0. See ../upstream/NOTICE.
package io.tofo.app.alpha;
import java.io.*;
import java.util.*;
import java.net.*;
import java.util.concurrent.*;
import java.nio.charset.StandardCharsets;
public class NasHttpServer {

    public interface LogListener {
        void onLog(String msg);
    }

    private final int port;
    private final File rootDir;
    private final boolean authEnabled;
    private final String username;
    private final String password;
    private final boolean readOnly;
    private final LogListener logListener;

    private ServerSocket serverSocket;
    private Thread acceptThread;
    private ExecutorService executor;
    private volatile boolean running = false;

    static volatile long last;
    final long started=System.nanoTime();
    int port(){return serverSocket.getLocalPort();}
    private final Set<Socket> clients=ConcurrentHashMap.newKeySet();
    public NasHttpServer(int port, File rootDir, boolean authEnabled, String username, String password, boolean readOnly, LogListener logListener) {
        this.port = port;
        this.rootDir = rootDir;
        this.authEnabled = authEnabled;
        this.username = username != null ? username : "";
        this.password = password != null ? password : "";
        this.readOnly = readOnly;
        this.logListener = logListener;
    }

    public void start() throws IOException {
        if (!rootDir.exists()) {
            rootDir.mkdirs();
        }
        serverSocket = new ServerSocket();
        serverSocket.setReuseAddress(true);
        try { serverSocket.bind(new InetSocketAddress(port)); }
        catch(IOException failure){ serverSocket.close(); throw failure; }
        last=0;
        running = true;
        executor = Executors.newCachedThreadPool();
        log("NAS 启动成功 · 端口 "+port);

        acceptThread = new Thread(() -> {
            while (running && !serverSocket.isClosed()) {
                try {
                    Socket client = serverSocket.accept();

                    if (!running || clients.size()>=12 || !(client.getInetAddress().isLoopbackAddress()||client.getInetAddress().isSiteLocalAddress())){client.close();continue;}
                    clients.add(client);
                    try{executor.execute(()->{try{handleClient(client);}finally{clients.remove(client);}});}
                    catch(RejectedExecutionException e){clients.remove(client);client.close();}
                } catch (IOException e) {
                    if (running) {
                        log("连接异常: " + e.getMessage());
                    }
                }
            }
        }, "NasAcceptThread");
        acceptThread.start();
    }

    public void stop() {
        running = false;
        try {
            if (serverSocket != null) serverSocket.close();
        } catch (IOException ignored) {
        }
        if(acceptThread!=null)try{acceptThread.join(400);}catch(InterruptedException e){Thread.currentThread().interrupt();}
        for(Socket c:clients)try{c.close();}catch(IOException ignored){}
        if (executor != null) {
            executor.shutdownNow();
        }
        log("NAS 服务已停止");
    }

    private void log(String msg) {
        if (logListener != null) {
            logListener.onLog(msg);
        }
    }

    private void handleClient(Socket socket) {
        try {
            socket.setSoTimeout(30000);
            BufferedInputStream in = new BufferedInputStream(socket.getInputStream(), 65536);
            OutputStream out = socket.getOutputStream();

            String requestLine = readLine(in);
            if (requestLine == null || requestLine.isEmpty()) {
                socket.close();
                return;
            }

            String[] parts = requestLine.split(" ");
            if (parts.length < 2) {
                sendSimple(out, 400, "Bad Request", "Bad Request");
                socket.close();
                return;
            }

            String method = parts[0].toUpperCase(Locale.US);
            String rawTarget = parts[1];

            Map<String, String> headers = new HashMap<>();
            String line;
            while ((line = readLine(in)) != null && !line.isEmpty()) {
                if(headers.size()>64)throw new IOException();
                int idx = line.indexOf(':');
                if (idx > 0) {
                    headers.put(line.substring(0, idx).trim().toLowerCase(Locale.US), line.substring(idx + 1).trim());
                }
            }

            if (!authEnabled || password.isEmpty() || !checkAuth(headers.get("authorization"))) {
                byte[] body = "401 Unauthorized".getBytes(StandardCharsets.UTF_8);
                String resp = "HTTP/1.1 401 Unauthorized\r\n" +
                        "WWW-Authenticate: Basic realm=\"PocketNAS\"\r\n" +
                        "Cache-Control: no-store\r\nContent-Type: text/plain; charset=utf-8\r\n" +
                        "Content-Length: " + body.length + "\r\n" +
                        "Connection: close\r\n\r\n";
                out.write(resp.getBytes(StandardCharsets.UTF_8));
                out.write(body);
                out.flush();
                socket.close();
                return;
            }


            last=System.currentTimeMillis();
            if(readOnly && method.equals("PUT")){sendSimple(out,403,"Forbidden","");socket.close();return;}
            FilesApi.route(method,rawTarget,headers,in,out,rootDir,started,this);
            out.flush();
            socket.close();
        } catch (Exception e) {
            try {
                socket.close();
            } catch (IOException ignored) {
            }
        }
    }

    private boolean checkAuth(String authHeader) {
        if (authHeader == null || !authHeader.startsWith("Basic ")) return false;
        try {
            String b64 = authHeader.substring(6).trim();
            String decoded = new String(Base64.getDecoder().decode(b64), StandardCharsets.UTF_8);
            int idx = decoded.indexOf(':');
            if (idx < 0) return false;
            return username.equals(decoded.substring(0, idx)) && password.equals(decoded.substring(idx + 1));
        } catch (Exception e) {
            return false;
        }
    }

    void serveFileWithRange(File file, boolean headOnly, boolean asAttachment, String rangeHeader, OutputStream out) throws IOException {
        long fileLen = file.length();
        long start = 0;
        long end = fileLen > 0 ? fileLen - 1 : 0;
        boolean isPartial = false;

        if (rangeHeader != null && rangeHeader.startsWith("bytes=") && fileLen > 0) {
            String spec = rangeHeader.substring(6).trim();
            int dash = spec.indexOf('-');
            if (dash >= 0) {
                String sStart = spec.substring(0, dash).trim();
                String sEnd = spec.substring(dash + 1).trim();
                if (!sStart.isEmpty()) {
                    start = Long.parseLong(sStart);
                    end = sEnd.isEmpty() ? (fileLen - 1) : Math.min(Long.parseLong(sEnd), fileLen - 1);
                } else if (!sEnd.isEmpty()) {
                    long suffix = Long.parseLong(sEnd);
                    start = Math.max(0, fileLen - suffix);
                    end = fileLen - 1;
                }
                if (start <= end && start < fileLen) {
                    isPartial = true;
                } else {
                    sendSimple(out, 416, "Range Not Satisfiable", "");
                    return;
                }
            }
        }

        long contentLen = fileLen == 0 ? 0 : (end - start + 1);
        String mime = "application/octet-stream";
        StringBuilder hdr = new StringBuilder();
        hdr.append(isPartial ? "HTTP/1.1 206 Partial Content\r\n" : "HTTP/1.1 200 OK\r\n");
        hdr.append("Content-Type: ").append(mime).append("\r\n");
        hdr.append("Accept-Ranges: bytes\r\n");
        hdr.append("Content-Length: ").append(contentLen).append("\r\n");
        if (isPartial) {
            hdr.append("Content-Range: bytes ").append(start).append("-").append(end).append("/").append(fileLen).append("\r\n");
        }
        if (asAttachment) {
            String encodedName = URLEncoder.encode(file.getName(), "UTF-8").replace("+", "%20");
            hdr.append("Content-Disposition: attachment; filename*=UTF-8''").append(encodedName).append("\r\n");
        }
        hdr.append("Connection: close\r\n\r\n");
        out.write(hdr.toString().getBytes(StandardCharsets.UTF_8));

        if (!headOnly && contentLen > 0) {
            try (RandomAccessFile raf = new RandomAccessFile(file, "r")) {
                raf.seek(start);
                byte[] buf = new byte[65536];
                long remaining = contentLen;
                while (remaining > 0) {
                    int read = raf.read(buf, 0, (int) Math.min(buf.length, remaining));
                    if (read < 0) break;
                    out.write(buf, 0, read);

                    remaining -= read;
                }
            }
        }
    }

    private String readLine(InputStream in) throws IOException {
        ByteArrayOutputStream baos = new ByteArrayOutputStream();
        int b;
        while ((b = in.read()) != -1) {
            if (b == '\n') break;
            if(baos.size()>8192)throw new IOException();
            if (b != '\r') baos.write(b);
        }
        if (b == -1 && baos.size() == 0) return null;
        return baos.toString("UTF-8");
    }

    void sendSimple(OutputStream out, int code, String status, String bodyText) throws IOException {
        byte[] body = bodyText.getBytes(StandardCharsets.UTF_8);
        String resp = "HTTP/1.1 " + code + " " + status + "\r\n" +
                "Cache-Control: no-store\r\nContent-Type: text/plain; charset=utf-8\r\n" +
                "Content-Length: " + body.length + "\r\n" +
                "Connection: close\r\n\r\n";
        out.write(resp.getBytes(StandardCharsets.UTF_8));
        if (body.length > 0) out.write(body);
    }

}
