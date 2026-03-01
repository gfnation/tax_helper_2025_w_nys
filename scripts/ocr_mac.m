#import <Foundation/Foundation.h>
#import <Vision/Vision.h>
#import <AppKit/AppKit.h>

int main(int argc, const char * argv[]) {
    @autoreleasepool {
        if (argc < 2) {
            printf("Usage: ocr <image_path>\n");
            return 1;
        }

        NSString *path = [NSString stringWithUTF8String:argv[1]];
        NSImage *image = [[NSImage alloc] initWithContentsOfFile:path];
        if (!image) {
            fprintf(stderr, "Error: Could not load image at %s\n", argv[1]);
            return 1;
        }

        CGImageRef cgImage = [image CGImageForProposedRect:NULL context:NULL hints:NULL];
        if (!cgImage) {
            fprintf(stderr, "Error: Could not get CGImage\n");
            return 1;
        }

        VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:cgImage options:@{}];
        VNRecognizeTextRequest *request = [[VNRecognizeTextRequest alloc] initWithCompletionHandler:^(VNRequest * _Nonnull request, NSError * _Nullable error) {
            if (error) {
                fprintf(stderr, "Error: %s\n", [[error localizedDescription] UTF8String]);
                exit(1);
            }

            NSMutableArray *results = [NSMutableArray array];
            for (VNRecognizedTextObservation *observation in request.results) {
                VNRecognizedText *topCandidate = [[observation topCandidates:1] firstObject];
                if (topCandidate) {
                    CGRect rect = [observation boundingBox];
                    NSDictionary *item = @{
                        @"text": [topCandidate string],
                        @"x": @(rect.origin.x),
                        @"y": @(rect.origin.y),
                        @"w": @(rect.size.width),
                        @"h": @(rect.size.height)
                    };
                    [results addObject:item];
                }
            }

            NSData *jsonData = [NSJSONSerialization dataWithJSONObject:results options:0 error:nil];
            NSString *jsonString = [[NSString alloc] initWithData:jsonData encoding:NSUTF8StringEncoding];
            printf("%s\n", [jsonString UTF8String]);
        }];

        request.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
        request.usesLanguageCorrection = YES;

        NSError *error = nil;
        [handler performRequests:@[request] error:&error];
        if (error) {
            fprintf(stderr, "Error: %s\n", [[error localizedDescription] UTF8String]);
            return 1;
        }
    }
    return 0;
}
