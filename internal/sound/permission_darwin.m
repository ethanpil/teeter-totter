#import <AVFoundation/AVFoundation.h>

int tt_microphone_status(void) {
	return (int)[AVCaptureDevice authorizationStatusForMediaType:AVMediaTypeAudio];
}

// The answer is read with tt_microphone_status.
void tt_request_microphone(void) {
	[AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL granted) {
		(void)granted;
	}];
}
