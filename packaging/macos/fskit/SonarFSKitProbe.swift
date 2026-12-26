import Foundation
import FSKit

let semaphore = DispatchSemaphore(value: 0)
var modules: [FSModuleIdentity] = []
var failure: Error?

FSClient.shared.fetchInstalledExtensions { list, error in
    modules = list ?? []
    failure = error
    semaphore.signal()
}

if semaphore.wait(timeout: .now() + 8) == .timedOut {
    FileHandle.standardError.write(Data("sonar-fskit-probe: timed out waiting for FSKit\n".utf8))
    exit(2)
}
if let failure {
    FileHandle.standardError.write(Data("sonar-fskit-probe: \(failure.localizedDescription)\n".utf8))
    exit(1)
}

for module in modules {
    let state = module.isEnabled ? "enabled" : "disabled"
    print("\(module.bundleIdentifier)\t\(state)\t\(module.url.path)")
}
