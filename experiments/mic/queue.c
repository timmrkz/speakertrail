// A copy of cmd/speakertrail-app/microphone_darwin.c, for the experiment
// only. micRate also reads the default input device's own rate.

#include <stdbool.h>
#include <stdint.h>
#include <AudioToolbox/AudioToolbox.h>
#include <CoreAudio/CoreAudio.h>

#include "_cgo_export.h"

static void micBuffer(void *mic, AudioQueueRef queue, AudioQueueBufferRef buffer,
		const AudioTimeStamp *when, UInt32 packets, const AudioStreamPacketDescription *described) {
	(void)packets;
	(void)described;
	micHeard((uintptr_t)mic, buffer->mAudioData, buffer->mAudioDataByteSize, when ? when->mSampleTime : -1);
	AudioQueueEnqueueBuffer(queue, buffer, 0, NULL);
}

int32_t micMake(uintptr_t mic, double rate, uint32_t frames, int buffers, AudioQueueRef *queue) {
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
	OSStatus status = AudioQueueNewInput(&format, micBuffer, (void *)mic, NULL, NULL, 0, queue);
	if (status != noErr) {
		*queue = NULL;
		return status;
	}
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

int32_t micStart(AudioQueueRef queue) { return AudioQueueStart(queue, NULL); }

void micClose(AudioQueueRef queue) {
	AudioQueueStop(queue, true);
	AudioQueueDispose(queue, true);
}

int32_t micDevice(double *rate, uint32_t *transport, uint32_t *channels) {
	AudioObjectPropertyAddress where = {kAudioHardwarePropertyDefaultInputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
	AudioDeviceID device = 0;
	UInt32 size = sizeof(device);
	OSStatus status = AudioObjectGetPropertyData(kAudioObjectSystemObject, &where, 0, NULL, &size, &device);
	if (status != noErr) return status;
	where.mSelector = kAudioDevicePropertyNominalSampleRate;
	size = sizeof(*rate);
	status = AudioObjectGetPropertyData(device, &where, 0, NULL, &size, rate);
	if (status != noErr) return status;
	where.mSelector = kAudioDevicePropertyTransportType;
	size = sizeof(*transport);
	AudioObjectGetPropertyData(device, &where, 0, NULL, &size, transport);
	where.mSelector = kAudioDevicePropertyStreamConfiguration;
	where.mScope = kAudioObjectPropertyScopeInput;
	*channels = 0;
	if (AudioObjectGetPropertyDataSize(device, &where, 0, NULL, &size) == noErr && size > 0) {
		AudioBufferList *list = malloc(size);
		if (AudioObjectGetPropertyData(device, &where, 0, NULL, &size, list) == noErr) {
			for (UInt32 i = 0; i < list->mNumberBuffers; i++) *channels += list->mBuffers[i].mNumberChannels;
		}
		free(list);
	}
	return 0;
}
