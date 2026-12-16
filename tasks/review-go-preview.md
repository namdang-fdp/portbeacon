# PortBeacon Go Preview

## Chạy bản để review

Bản ứng viên nằm trên nhánh `rewrite/go-tauri`. Go sở hữu logic nghiệp vụ mới và giao diện React dùng JavaScript. Profile `go-preview` biên dịch shell Tauri riêng cho ứng viên. Profile mặc định tiếp tục chạy bản ở commit `547b30f` để đối chiếu.

```sh
npm ci
npm run go:dev
```

Đóng gói Linux để review, dùng Tauri system dependencies, Node.js, Go và Rust như khi phát triển.

```sh
npm run go:build -- --debug --bundles deb --ci
```

## Phạm vi và xác minh

| Luồng | Bản hiện tại | Kết quả trên máy Linux |
| --- | --- | --- |
| Ports và process | TCP listeners, bộ lọc, nhóm family, chi tiết, xác nhận trước khi dừng PID/family, Fast Kill theo runtime của các listener | Thử listener tự tạo qua IPC, đọc chi tiết rồi dừng với danh sách family. Mở gói Tauri thật và thấy listener trên UI. |
| History và hệ thống | Open/close/takeover trong phiên, CPU/RAM/dung lượng volume chứa thư mục home, lịch sử lấy mẫu | Kiểm tra listener biến mất, sự kiện closed và dữ liệu memory. Test các trường hợp diff, lỗi scan và hai mẫu CPU. |
| Docker | List trên socket cục bộ, nhóm Compose, start/stop/restart và log có giới hạn | Thử list, start, follow log và stop trên container riêng được tạo từ image đã có. Container này đã được dọn sau test. |
| Thiết bị | Android AVD và iOS Simulator discovery, lệnh start/stop/restart/reset và log | Thử Android discovery và thông báo iOS cần macOS. Thao tác trên emulator/simulator thật còn chờ kiểm tra. |
| Công cụ cục bộ | Nhận diện một số tên AI process, liệt kê Ollama và JVM, chọn unload Ollama cục bộ hoặc mở chi tiết process | Chạy test parser và xác thực model. Ollama và các tổ hợp runtime thật còn chờ review. |
| Xuất và desktop | Xuất snapshot CSV/JSON, tray Show/Hide/Quit, thiết lập theme và start at login, nhập saved filters/grouping từ khóa WebView cũ nếu cùng origin | Xác nhận Go xuất file thật và gói Linux chứa sidecar cùng MIT nguyên bản. Tray khởi tạo trong app Linux. Chưa kiểm chứng nâng cấp hoặc start at login qua phiên OS. |

Các lệnh đã chạy gồm `go -C backend test -race ./...`, `go -C backend vet ./...`, `npm run check`, `npm run build`, `cargo test --locked --manifest-path src-tauri/Cargo.toml` và Clippy cho profile preview. Rust baseline có 42 test pass. Sidecar đã cross-compile cho Windows x64, macOS arm64 và macOS x64. Ma trận CI có job build preview, còn chạy native và nghiệm thu bộ cài ngoài Linux là các mốc đang mở.

## Khoảng trống trước khi thay bản mặc định

- Luồng xin quyền nâng cao theo OS, phân loại đầy đủ của Fast Kill và các ca PID thay đổi giữa lúc xác nhận và thao tác.
- GPU, metadata process chi tiết theo công cụ, cùng phạm vi phân loại AI đầy đủ của baseline.
- Docker stats, đồng bộ danh sách theo event và điều hướng hai chiều giữa container và port. Preview dùng refresh định kỳ cho danh sách.
- Tray actions, menu native bản địa hóa, log export, toàn bộ 28 locale, phím tắt, profile và thiết lập nhiều panel.
- Kiểm tra hành vi SDK, start at login, nâng cấp, rollback và bộ cài trên macOS/Windows. Đối chiếu toàn bộ [checklist](todo.md) trước khi bỏ bản Rust/React cũ.

README và gói cài vẫn giữ nguồn portiye và toàn văn giấy phép MIT của Mustafa Savul.
