import SwiftUI
import AVFoundation
import Vision
import PhotosUI
import UIKit

final class QRScannerController: NSObject, ObservableObject, AVCaptureMetadataOutputObjectsDelegate {
    @Published var authorizationStatus: AVAuthorizationStatus = AVCaptureDevice.authorizationStatus(for: .video)
    @Published var torchOn = false
    @Published var torchAvailable = false
    @Published var cameraError = ""

    let session = AVCaptureSession()
    var onDetected: ((String) -> Void)?

    private let sessionQueue = DispatchQueue(label: "io.github.sonarapp.camera")
    private let metadataOutput = AVCaptureMetadataOutput()
    private var configured = false
    private var videoDevice: AVCaptureDevice?
    private var lastDetection = Date.distantPast
    private var scanningEnabled = true

    func setScanningEnabled(_ enabled: Bool) {
        scanningEnabled = enabled
    }

    func refreshAuthorization() {
        let status = AVCaptureDevice.authorizationStatus(for: .video)
        DispatchQueue.main.async {
            self.authorizationStatus = status
        }
        if status == .authorized {
            configureAndStart()
        }
    }

    func requestPermission() {
        AVCaptureDevice.requestAccess(for: .video) { granted in
            DispatchQueue.main.async {
                self.authorizationStatus = AVCaptureDevice.authorizationStatus(for: .video)
                if granted {
                    self.configureAndStart()
                }
            }
        }
    }

    func configureAndStart() {
        sessionQueue.async { [weak self] in
            guard let self else { return }
            if !self.configured {
                self.configureLocked()
            }
            if self.configured && !self.session.isRunning {
                self.session.startRunning()
            }
        }
    }

    private func configureLocked() {
        session.beginConfiguration()
        session.sessionPreset = .high
        guard let device = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: .back)
            ?? AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: .front)
            ?? AVCaptureDevice.default(for: .video) else {
            session.commitConfiguration()
            publishError("未找到可用相机")
            return
        }
        do {
            let input = try AVCaptureDeviceInput(device: device)
            guard session.canAddInput(input) else {
                session.commitConfiguration()
                publishError("无法打开相机")
                return
            }
            session.addInput(input)
        } catch {
            session.commitConfiguration()
            publishError("无法打开相机")
            return
        }
        guard session.canAddOutput(metadataOutput) else {
            session.commitConfiguration()
            publishError("无法打开相机")
            return
        }
        session.addOutput(metadataOutput)
        metadataOutput.setMetadataObjectsDelegate(self, queue: .main)
        if metadataOutput.availableMetadataObjectTypes.contains(.qr) {
            metadataOutput.metadataObjectTypes = [.qr]
        } else {
            metadataOutput.metadataObjectTypes = metadataOutput.availableMetadataObjectTypes
        }
        videoDevice = device
        let torch = device.hasTorch
        DispatchQueue.main.async {
            self.torchAvailable = torch
        }
        configured = true
        session.commitConfiguration()
    }

    private func publishError(_ message: String) {
        DispatchQueue.main.async {
            self.cameraError = message
        }
    }

    func stop() {
        setTorch(false)
        sessionQueue.async { [weak self] in
            guard let self else { return }
            if self.session.isRunning {
                self.session.stopRunning()
            }
        }
    }

    func setTorch(_ on: Bool) {
        sessionQueue.async { [weak self] in
            guard let self, let device = self.videoDevice, device.hasTorch else { return }
            do {
                try device.lockForConfiguration()
                if device.isTorchAvailable {
                    device.torchMode = on ? .on : .off
                }
                device.unlockForConfiguration()
                DispatchQueue.main.async {
                    self.torchOn = on
                }
            } catch {
                // Torch is best-effort.
            }
        }
    }

    func metadataOutput(_ output: AVCaptureMetadataOutput, didOutput metadataObjects: [AVMetadataObject], from connection: AVCaptureConnection) {
        guard scanningEnabled,
              let object = metadataObjects.first as? AVMetadataMachineReadableCodeObject,
              object.type == .qr,
              let raw = object.stringValue else {
            return
        }
        let now = Date()
        if now.timeIntervalSince(lastDetection) < 1.2 {
            return
        }
        lastDetection = now
        onDetected?(raw)
    }
}

final class CameraPreviewUIView: UIView {
    override class var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }
    var previewLayer: AVCaptureVideoPreviewLayer { layer as! AVCaptureVideoPreviewLayer }
}

struct CameraPreviewView: UIViewRepresentable {
    let session: AVCaptureSession

    func makeUIView(context: Context) -> CameraPreviewUIView {
        let view = CameraPreviewUIView()
        view.backgroundColor = .black
        view.previewLayer.session = session
        view.previewLayer.videoGravity = .resizeAspectFill
        return view
    }

    func updateUIView(_ uiView: CameraPreviewUIView, context: Context) {
        if uiView.previewLayer.session !== session {
            uiView.previewLayer.session = session
        }
    }
}

private let scannerBackground = Color(hex: 0x08090A)
private let scannerText = Color(hex: 0xECEEF1)
private let scannerSecondary = Color(hex: 0x9A9EA8)

struct ScannerScreen: View {
    @EnvironmentObject private var store: SonarStore
    @StateObject private var camera = QRScannerController()
    @State private var selectedPhoto: PhotosPickerItem? = nil
    @State private var decodingPhoto = false

    var body: some View {
        ZStack {
            scannerBackground.ignoresSafeArea()
            if camera.authorizationStatus == .authorized {
                CameraPreviewView(session: camera.session)
                    .ignoresSafeArea()
                ScannerMaskShape()
                    .fill(Color.black.opacity(0.58), style: FillStyle(eoFill: true))
                    .ignoresSafeArea()
                    .allowsHitTesting(false)
                scannerOverlay
            } else {
                permissionContent
            }
        }
        .background(scannerBackground.ignoresSafeArea())
        .preferredColorScheme(.dark)
        .onAppear {
            camera.onDetected = { raw in
                store.handleScannedQr(raw)
            }
            camera.refreshAuthorization()
            updateScanning()
        }
        .onDisappear {
            camera.stop()
        }
        .onChange(of: store.scanBusy) { _, _ in
            updateScanning()
        }
        .onChange(of: store.scanNotice) { _, _ in
            updateScanning()
        }
        .onChange(of: selectedPhoto) { _, item in
            handlePhoto(item)
        }
        .task(id: store.scanNotice?.id) {
            guard let notice = store.scanNotice, notice.transient else { return }
            try? await Task.sleep(nanoseconds: 1_800_000_000)
            guard !Task.isCancelled else { return }
            if store.scanNotice?.id == notice.id {
                store.clearScanNotice()
            }
        }
    }

    private func updateScanning() {
        camera.setScanningEnabled(!store.scanBusy && store.scanNotice == nil)
    }

    private var scannerOverlay: some View {
        ZStack {
            VStack {
                HStack {
                    ScannerRoundButton(icon: SonarIcons.close, accessibilityLabel: "关闭扫码") {
                        store.scannerPresented = false
                    }
                    .accessibilityIdentifier("scannerCloseButton")
                    Spacer()
                    if camera.torchAvailable {
                        ScannerRoundButton(
                            icon: camera.torchOn ? SonarIcons.flashOn : SonarIcons.flashOff,
                            accessibilityLabel: camera.torchOn ? "关闭手电筒" : "打开手电筒",
                            tint: camera.torchOn ? Color(hex: 0xFFD166) : .white
                        ) {
                            camera.setTorch(!camera.torchOn)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 12)
                Spacer()
            }

            VStack {
                Spacer()
                ZStack {
                    ViewfinderFrame()
                        .frame(width: 260, height: 260)
                    if store.scanBusy || decodingPhoto {
                        SonarLoadingIndicator(size: 28, color: .white)
                    }
                }
                .offset(y: -34)
                Spacer()
            }

            VStack(spacing: 8) {
                Spacer()
                if let notice = store.scanNotice {
                    ScannerNoticeCard(notice: notice) {
                        store.clearScanNotice()
                    }
                }
                if !camera.cameraError.isEmpty {
                    Text(camera.cameraError)
                        .font(.system(size: 13))
                        .foregroundStyle(Color(hex: 0xFFB4BC))
                        .multilineTextAlignment(.center)
                        .padding(.bottom, 6)
                }
                Text("扫描电脑上的二维码")
                    .font(.system(size: 17, weight: .semibold))
                    .foregroundStyle(.white)
                Text("在电脑「添加设备」中选择「用手机扫码」")
                    .font(.system(size: 13))
                    .foregroundStyle(.white.opacity(0.68))
                    .multilineTextAlignment(.center)
                Spacer().frame(height: 6)
                albumPickerButton
            }
            .padding(.horizontal, 24)
            .padding(.bottom, 22)
        }
    }

    private var albumPickerButton: some View {
        PhotosPicker(selection: $selectedPhoto, matching: .images, photoLibrary: .shared()) {
            HStack(spacing: 8) {
                if decodingPhoto {
                    SonarLoadingIndicator(size: 18, color: .white)
                } else {
                    Image(systemName: SonarIcons.image)
                        .font(.system(size: 16, weight: .medium))
                }
                Text("从相册选择")
                    .font(.system(size: 14, weight: .medium))
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 20)
            .padding(.vertical, 12)
            .background(Capsule().fill(Color.white.opacity(0.14)))
            .overlay(Capsule().strokeBorder(Color.white.opacity(0.24), lineWidth: 1))
        }
        .buttonStyle(.plain)
        .disabled(decodingPhoto)
        .accessibilityIdentifier("scannerAlbumButton")
    }

    private var permissionContent: some View {
        let denied = camera.authorizationStatus == .denied || camera.authorizationStatus == .restricted
        return ZStack {
            VStack {
                HStack {
                    ScannerRoundButton(icon: SonarIcons.close, accessibilityLabel: "关闭扫码") {
                        store.scannerPresented = false
                    }
                    .accessibilityIdentifier("scannerCloseButton")
                    Spacer()
                }
                .padding(16)
                Spacer()
            }
            VStack(spacing: 0) {
                RoundedRectangle(cornerRadius: 24, style: .continuous)
                    .fill(Color(hex: 0x1A1B1E))
                    .frame(width: 72, height: 72)
                    .overlay(
                        Image(systemName: SonarIcons.camera)
                            .font(.system(size: 28, weight: .medium))
                            .foregroundStyle(scannerText)
                    )
                Spacer().frame(height: 20)
                Text("需要相机权限")
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundStyle(scannerText)
                Spacer().frame(height: 8)
                Text("只用于扫描电脑上的配对二维码，不会上传或保存照片。")
                    .font(.system(size: 14))
                    .lineSpacing(4)
                    .foregroundStyle(scannerSecondary)
                    .multilineTextAlignment(.center)
                Spacer().frame(height: 24)
                Button {
                    if denied {
                        if let url = URL(string: UIApplication.openSettingsURLString) {
                            UIApplication.shared.open(url)
                        }
                    } else {
                        camera.requestPermission()
                    }
                } label: {
                    Text(denied ? "去系统设置开启" : "允许使用相机")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Color(hex: 0x0D0E10))
                        .frame(maxWidth: .infinity)
                        .frame(height: 54)
                        .background(Capsule().fill(scannerText))
                }
                .buttonStyle(.plain)
                Spacer().frame(height: 10)
                PhotosPicker(selection: $selectedPhoto, matching: .images, photoLibrary: .shared()) {
                    HStack(spacing: 8) {
                        Image(systemName: SonarIcons.image)
                            .font(.system(size: 16, weight: .medium))
                        Text("从相册选择")
                            .font(.system(size: 15, weight: .medium))
                    }
                    .foregroundStyle(scannerText)
                    .frame(maxWidth: .infinity)
                    .frame(height: 52)
                    .background(Capsule().fill(Color.clear))
                    .overlay(Capsule().strokeBorder(Color(hex: 0x3B3E46), lineWidth: 1))
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("scannerAlbumButton")
            }
            .padding(.horizontal, 32)
        }
    }

    private func handlePhoto(_ item: PhotosPickerItem?) {
        guard let item else { return }
        decodingPhoto = true
        Task {
            let data = try? await item.loadTransferable(type: Data.self)
            let raw = data.flatMap { decodeQR(from: $0) }
            decodingPhoto = false
            selectedPhoto = nil
            if let raw {
                store.handleScannedQr(raw)
            } else {
                store.scanNotice = ScanNotice(message: "图片中没有找到二维码", transient: true)
            }
        }
    }
}

private func decodeQR(from data: Data) -> String? {
    guard let image = UIImage(data: data), let cgImage = image.cgImage else { return nil }
    let request = VNDetectBarcodesRequest()
    request.symbologies = [.qr]
    let handler = VNImageRequestHandler(cgImage: cgImage, options: [:])
    try? handler.perform([request])
    return request.results?.compactMap { $0.payloadStringValue }.first
}

struct ScannerMaskShape: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path(rect)
        let hole: CGFloat = 260
        let x = (rect.width - hole) / 2
        let y = rect.height / 2 - 34 - hole / 2
        path.addRoundedRect(
            in: CGRect(x: x, y: y, width: hole, height: hole),
            cornerSize: CGSize(width: 24, height: 24)
        )
        return path
    }
}

private struct ViewfinderFrame: View {
    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 60.0)) { context in
            let t = context.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 4.0) / 4.0
            let progress = t < 0.5 ? t * 2.0 : (1.0 - t) * 2.0
            Canvas { canvas, size in
                let length: CGFloat = 26
                let radius: CGFloat = 24
                let stroke: CGFloat = 3.5
                var path = Path()
                // Top-left
                path.move(to: CGPoint(x: 0, y: length))
                path.addLine(to: CGPoint(x: 0, y: radius))
                path.addQuadCurve(to: CGPoint(x: radius, y: 0), control: CGPoint(x: 0, y: 0))
                path.addLine(to: CGPoint(x: length, y: 0))
                // Top-right
                path.move(to: CGPoint(x: size.width - radius, y: 0))
                path.addLine(to: CGPoint(x: size.width - length, y: 0))
                path.move(to: CGPoint(x: size.width - radius, y: 0))
                path.addQuadCurve(to: CGPoint(x: size.width, y: radius), control: CGPoint(x: size.width, y: 0))
                path.addLine(to: CGPoint(x: size.width, y: length))
                // Bottom-left
                path.move(to: CGPoint(x: 0, y: size.height - length))
                path.addLine(to: CGPoint(x: 0, y: size.height - radius))
                path.addQuadCurve(to: CGPoint(x: radius, y: size.height), control: CGPoint(x: 0, y: size.height))
                path.addLine(to: CGPoint(x: length, y: size.height))
                // Bottom-right
                path.move(to: CGPoint(x: size.width - radius, y: size.height))
                path.addLine(to: CGPoint(x: size.width - length, y: size.height))
                path.move(to: CGPoint(x: size.width - radius, y: size.height))
                path.addQuadCurve(to: CGPoint(x: size.width, y: size.height - radius), control: CGPoint(x: size.width, y: size.height))
                path.addLine(to: CGPoint(x: size.width, y: size.height - length))
                canvas.stroke(
                    path,
                    with: .color(.white),
                    style: StrokeStyle(lineWidth: stroke, lineCap: .round, lineJoin: .round)
                )
                let padding: CGFloat = 18
                let y = padding + (size.height - padding * 2) * progress
                var line = Path()
                line.move(to: CGPoint(x: padding, y: y))
                line.addLine(to: CGPoint(x: size.width - padding, y: y))
                canvas.stroke(
                    line,
                    with: .color(.white.opacity(0.85)),
                    style: StrokeStyle(lineWidth: 1.5, lineCap: .round)
                )
            }
        }
    }
}

private struct ScannerRoundButton: View {
    let icon: String
    let accessibilityLabel: String
    var tint: Color = .white
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 17, weight: .medium))
                .foregroundStyle(tint)
                .frame(width: 44, height: 44)
                .background(Circle().fill(Color.black.opacity(0.42)))
                .overlay(Circle().strokeBorder(Color.white.opacity(0.16), lineWidth: 1))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(accessibilityLabel)
    }
}

private struct ScannerNoticeCard: View {
    let notice: ScanNotice
    let onDismiss: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(notice.message)
                .font(.system(size: 13))
                .lineSpacing(3)
                .foregroundStyle(scannerText)
                .frame(maxWidth: .infinity, alignment: .leading)
            if !notice.transient {
                HStack {
                    Spacer()
                    Button("知道了") {
                        onDismiss()
                    }
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(scannerText)
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .background(RoundedRectangle(cornerRadius: 16, style: .continuous).fill(Color(hex: 0x1A1B1E)))
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .strokeBorder(Color(hex: 0x3B3E46), lineWidth: 1)
        )
        .padding(.bottom, 6)
    }
}
