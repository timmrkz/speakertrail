// The Mac's microphone and speakers, audio queues of Apple's
// AudioToolbox. The Go side, and why it is built so, is
// microphone_darwin.go. The C is here
// rather than above its import "C", because that file exports micHeard,
// and cgo then copies what is above the import into two files, where a
// definition would be made twice.

#include <stdbool.h>
#include <stdint.h>
#include <AudioToolbox/AudioToolbox.h>

#include "_cgo_export.h"

// micBuffer is the callback of the queue, on one of its own threads, for
// each buffer it has filled. What it wrote goes to Go, with what the
// buffer holds at most, and the buffer back to the queue to be filled
// again. Once the queue stops, it refuses the buffer, which is what
// stopping is for.
static void micBuffer(void *mic, AudioQueueRef queue, AudioQueueBufferRef buffer,
		const AudioTimeStamp *when, UInt32 packets, const AudioStreamPacketDescription *described) {
	(void)when;
	(void)packets;
	(void)described;
	micHeard((uintptr_t)mic, buffer->mAudioData, buffer->mAudioDataByteSize, buffer->mAudioDataBytesCapacity);
	AudioQueueEnqueueBuffer(queue, buffer, 0, NULL);
}

// micMake makes a queue that records the default input device, mono, as
// 32-bit floats at rate, and gives it buffers of frames each. It gives a
// status other than 0 when it cannot, with the call that failed in step,
// 1 for making the queue and 2 for its buffers, and leaves no queue
// behind. The queue records nothing until micStart. The handle of the Go
// side is turned into the callback's pointer here, in C, so that Go's vet
// does not take it for a pointer into Go's memory.
int32_t micMake(uintptr_t mic, double rate, uint32_t frames, int buffers, AudioQueueRef *queue, int *step) {
	AudioStreamBasicDescription format = {0};
	format.mSampleRate = rate;
	format.mFormatID = kAudioFormatLinearPCM;
	format.mFormatFlags = kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked;
	format.mFramesPerPacket = 1;
	format.mChannelsPerFrame = 1;
	format.mBitsPerChannel = 32;
	format.mBytesPerFrame = sizeof(float);
	format.mBytesPerPacket = sizeof(float);
	*queue = NULL;
	*step = 1;
	OSStatus status = AudioQueueNewInput(&format, micBuffer, (void *)mic, NULL, NULL, 0, queue);
	if (status != noErr) {
		*queue = NULL;
		return status;
	}
	*step = 2;
	for (int i = 0; i < buffers && status == noErr; i++) {
		AudioQueueBufferRef buffer;
		status = AudioQueueAllocateBuffer(*queue, frames * sizeof(float), &buffer);
		if (status == noErr) {
			status = AudioQueueEnqueueBuffer(*queue, buffer, 0, NULL);
		}
	}
	if (status != noErr) {
		AudioQueueDispose(*queue, true);
		*queue = NULL;
	}
	return status;
}

// micStart starts the queue recording.
int32_t micStart(AudioQueueRef queue) {
	return AudioQueueStart(queue, NULL);
}

// micClose stops the queue at once and lets it go, its buffers with it,
// whether it ran or not. Both calls are synchronous: they return once the
// queue's thread is done, so no buffer reaches micHeard after this.
void micClose(AudioQueueRef queue) {
	AudioQueueStop(queue, true);
	AudioQueueDispose(queue, true);
}

// spkBuffer is the callback of a queue that plays, on one of its own
// threads, for each buffer it has played. Go fills it again, whole, and
// it goes back to the queue. Once the queue stops, it refuses the
// buffer, which is what stopping is for.
static void spkBuffer(void *spk, AudioQueueRef queue, AudioQueueBufferRef buffer) {
	UInt32 frames = buffer->mAudioDataBytesCapacity / sizeof(float);
	spkFill((uintptr_t)spk, buffer->mAudioData, frames);
	buffer->mAudioDataByteSize = frames * sizeof(float);
	AudioQueueEnqueueBuffer(queue, buffer, 0, NULL);
}

// spkOpen makes a queue that plays mono 32-bit floats at rate on the
// default output device, gives it buffers of frames each, filled by Go
// before it starts, and starts it. It gives a status other than 0 when it
// cannot, with the call that failed in step, 1 for making the queue, 2
// for its buffers and 3 for starting it, and leaves no queue behind.
int32_t spkOpen(uintptr_t spk, double rate, uint32_t frames, int buffers, AudioQueueRef *queue, int *step) {
	AudioStreamBasicDescription format = {0};
	format.mSampleRate = rate;
	format.mFormatID = kAudioFormatLinearPCM;
	format.mFormatFlags = kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked;
	format.mFramesPerPacket = 1;
	format.mChannelsPerFrame = 1;
	format.mBitsPerChannel = 32;
	format.mBytesPerFrame = sizeof(float);
	format.mBytesPerPacket = sizeof(float);
	*queue = NULL;
	*step = 1;
	OSStatus status = AudioQueueNewOutput(&format, spkBuffer, (void *)spk, NULL, NULL, 0, queue);
	if (status != noErr) {
		*queue = NULL;
		return status;
	}
	*step = 2;
	for (int i = 0; i < buffers && status == noErr; i++) {
		AudioQueueBufferRef buffer;
		status = AudioQueueAllocateBuffer(*queue, frames * sizeof(float), &buffer);
		if (status == noErr) {
			spkBuffer((void *)spk, *queue, buffer);
		}
	}
	if (status == noErr) {
		*step = 3;
		status = AudioQueueStart(*queue, NULL);
	}
	if (status != noErr) {
		AudioQueueDispose(*queue, true);
		*queue = NULL;
	}
	return status;
}

// micDevice reads the rate and the channels of the input device a
// running queue records from, as AudioToolbox sees them. A value it
// cannot read stays 0.
void micDevice(AudioQueueRef queue, double *rate, uint32_t *channels) {
	Float64 r = 0;
	UInt32 c = 0, size = sizeof(r);
	if (AudioQueueGetProperty(queue, kAudioQueueDeviceProperty_SampleRate, &r, &size) != noErr) {
		r = 0;
	}
	size = sizeof(c);
	if (AudioQueueGetProperty(queue, kAudioQueueDeviceProperty_NumberChannels, &c, &size) != noErr) {
		c = 0;
	}
	*rate = r;
	*channels = c;
}
