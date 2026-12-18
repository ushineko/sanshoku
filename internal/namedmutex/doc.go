/*
Package namedmutex takes the named global mutexes by which programs that
touch the same hardware take turns on Windows: the SMBus and Super I/O
mutexes OpenRGB, LibreHardwareMonitor and HWiNFO share (spec 044), and the
Razer device mutex OpenRGB, uncoil and PadForge share (spec 049).

It is one implementation of the wait, the thread pinning and the abandoned
case, used by pawnio and razer. Off Windows there is nothing in it.
*/
package namedmutex
