//go:build android || jnitest

package main

/*
#include <jni.h>
#include <stdlib.h>
static char *input(JNIEnv *env, jbyteArray a, jint *size){
 *size=(*env)->GetArrayLength(env,a);
 if(*size<0||*size>4194304)return NULL;
 char *p=malloc((size_t)*size+1);
 if(p)(*env)->GetByteArrayRegion(env,a,0,*size,(jbyte*)p);
 return p;
}
static jbyteArray output(JNIEnv *env,char *data, jint size){
 jbyteArray bytes=(*env)->NewByteArray(env,size);
 if(bytes&&size)(*env)->SetByteArrayRegion(env,bytes,0,size,(jbyte*)data);
 return bytes;
}
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

var native struct {
	sync.Mutex
	active *engine
}

// No Java references or Go pointers are retained across JNI calls.
//
//export Java_io_tofo_app_Core_exchange
func Java_io_tofo_app_Core_exchange(env *C.JNIEnv, _ C.jclass, op C.jint, data C.jbyteArray) C.jbyteArray {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var size C.jint
	p := C.input(env, data, &size)
	if p == nil {
		return 0
	}
	defer C.free(unsafe.Pointer(p))
	response := nativeCommand(int(op), C.GoBytes(unsafe.Pointer(p), C.int(size)))
	out := C.CString(response)
	defer C.free(unsafe.Pointer(out))
	return C.output(env, out, C.jint(len(response)))
}
func nativeCommand(op int, data []byte) (result string) {
	defer func() {
		if r := recover(); r != nil {
			result = fmt.Sprint("Error: ", r)
		}
	}()
	switch op {
	case 4:
		select {
		case req := <-frameRequests:
			return req
		case <-time.After(time.Second):
			return ""
		}
	case 5:
		acceptFrame(string(data))
		return ""
	}
	native.Lock()
	defer native.Unlock()
	switch op {
	case 1:
		if native.active != nil {
			return "Error: 服务已经运行"
		}
		var opts options
		if err := json.Unmarshal(data, &opts); err != nil {
			return "Error: 配置无效"
		}
		e, err := startEngine(opts)
		if err != nil {
			return "Error: " + err.Error()
		}
		native.active = e
	case 2:
		if native.active != nil {
			native.active.stop()
			native.active = nil
		}
		return ""
	case 6:
		if native.active == nil {
			return "Error: 请先启动服务"
		}
		return native.active.n.control(string(data))
	case 3:
		if native.active == nil {
			return "Error: 未运行"
		}
		e := native.active
		e.n.updateAddresses(string(data), e.bind, e.port)
	default:
		return "Error: 未知请求"
	}
	raw, _ := json.Marshal(native.active.info())
	return string(raw)
}
