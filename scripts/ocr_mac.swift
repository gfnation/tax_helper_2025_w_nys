import Foundation
import Vision
import AppKit

struct OCRResult: Codable {
    let text: String
    let x: Double
    let y: Double
    let w: Double
    let h: Double
}

func performOCR(imagePath: String) {
    guard let image = NSImage(contentsOfFile: imagePath) else {
        print("Error: Could not load image at \(imagePath)")
        exit(1)
    }

    guard let cgImage = image.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
        print("Error: Could not get CGImage")
        exit(1)
    }

    let requestHandler = VNImageRequestHandler(cgImage: cgImage, options: [:])
    let request = VNRecognizeTextRequest { (request, error) in
        if let error = error {
            print("Error: \(error.localizedDescription)")
            exit(1)
        }

        guard let observations = request.results as? [VNRecognizedTextObservation] else {
            return
        }

        var results = [OCRResult]()
        for observation in observations {
            guard let topCandidate = observation.topCandidates(1).first else { continue }
            
            let rect = observation.boundingBox
            results.append(OCRResult(
                text: topCandidate.string,
                x: Double(rect.origin.x),
                y: Double(rect.origin.y),
                w: Double(rect.size.width),
                h: Double(rect.size.height)
            ))
        }

        if let jsonData = try? JSONEncoder().encode(results),
           let jsonString = String(data: jsonData, encoding: .utf8) {
            print(jsonString)
        }
    }

    request.recognitionLevel = .accurate
    request.usesLanguageCorrection = true

    do {
        try requestHandler.perform([request])
    } catch {
        print("Error: \(error.localizedDescription)")
        exit(1)
    }
}

let args = CommandLine.arguments
if args.count < 2 {
    print("Usage: \(args[0]) <image_path>")
    exit(1)
}

performOCR(imagePath: args[1])
