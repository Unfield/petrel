#if os(iOS)
import PDFKit
import SwiftUI
import VisionKit

/// Scans paper with the camera, as Mail and Outlook do: the pages come
/// back as one PDF to attach.
struct DocumentScanner: UIViewControllerRepresentable {
    static var available: Bool { VNDocumentCameraViewController.isSupported }

    var done: (Data?) -> Void

    func makeUIViewController(context: Context) -> VNDocumentCameraViewController {
        let c = VNDocumentCameraViewController()
        c.delegate = context.coordinator
        return c
    }

    func updateUIViewController(_ c: VNDocumentCameraViewController, context: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    final class Coordinator: NSObject, VNDocumentCameraViewControllerDelegate {
        let done: (Data?) -> Void
        init(done: @escaping (Data?) -> Void) { self.done = done }

        func documentCameraViewController(_ c: VNDocumentCameraViewController, didFinishWith scan: VNDocumentCameraScan) {
            done(Self.pdf(scan))
        }

        func documentCameraViewControllerDidCancel(_ c: VNDocumentCameraViewController) { done(nil) }

        func documentCameraViewController(_ c: VNDocumentCameraViewController, didFailWithError error: Error) { done(nil) }

        /// The pages as a PDF, each scaled to at most A4 at 150 dpi so a
        /// scan stays a few hundred kilobytes a page.
        static func pdf(_ scan: VNDocumentCameraScan) -> Data? {
            let doc = PDFDocument()
            for i in 0..<scan.pageCount {
                let img = scan.imageOfPage(at: i)
                let maxSide: CGFloat = 1754
                let scale = min(1, maxSide / max(img.size.width, img.size.height))
                let size = CGSize(width: img.size.width * scale, height: img.size.height * scale)
                let small = UIGraphicsImageRenderer(size: size).image { _ in img.draw(in: CGRect(origin: .zero, size: size)) }
                guard let jpeg = small.jpegData(compressionQuality: 0.7), let page = UIImage(data: jpeg).flatMap(PDFPage.init(image:)) else { continue }
                doc.insert(page, at: doc.pageCount)
            }
            return doc.pageCount > 0 ? doc.dataRepresentation() : nil
        }
    }
}
#endif
