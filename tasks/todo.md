# Checklist triển khai PortBeacon

Kế hoạch ở [plan.md](plan.md). Kết quả đợt triển khai đầu tiên ở [review-go-preview.md](review-go-preview.md). Các mục chưa đủ nghiệm thu trên ma trận vẫn để mở. Các đường dẫn mới là dự kiến. Sau task 02, mọi task code chạy kiểm tra module đã đổi và ít nhất một luồng thực qua app hoặc fixture. Các lệnh dành cho đợt triển khai được thiết lập ở những task đầu.

## Giai đoạn 1 — Baseline và khả thi

### Task 01 — Đóng băng baseline

- [ ] Hoàn thành

Ghi luồng UI, tray, quyền, dữ liệu và khác biệt OS từ bản 547b30f để làm chuẩn đối chiếu.

**Nghiệm thu**

- [ ] Mỗi nhóm lệnh native và hành vi UI có một ca parity hoặc lý do phụ thuộc OS/SDK.

**Xác minh**

- [ ] Chạy npm run check, npm run build và cargo test trên bản baseline. Ghi trường hợp cần máy khác.

- **Phụ thuộc** Không có
- **Tệp dự kiến** `docs/parity.md`, `docs/baseline.md`
- **Quy mô** S (2 tệp dự kiến)

### Task 02 — Mở cửa sổ JavaScript nối Go

- [ ] Hoàn thành

Tạo bản ứng viên có cửa sổ JSX hiển thị trạng thái Go qua một yêu cầu đọc tối thiểu.

**Nghiệm thu**

- [ ] Hai yêu cầu đồng thời nhận đúng ID. Sidecar thoát tạo lỗi hữu ích, hội thoại đang chờ kết thúc và đóng app không để tiến trình mồ côi.

**Xác minh**

- [ ] Chạy go -C backend test ./..., npm run build, rồi mở npm run tauri dev và thử kết thúc sidecar.

- **Phụ thuộc** 01
- **Tệp dự kiến** `backend/go.mod`, `backend/cmd/portbeacon/main.go`, `src-tauri/src/bridge.rs`, `src/main.jsx`, `src-tauri/src/lib.rs`
- **Quy mô** M (5 tệp dự kiến)

### Task 03 — Thử bộ cài sidecar trên ba OS

- [ ] Hoàn thành

Dựng Go theo target và đóng gói qua Tauri; dùng thao tác thử vô hại để kiểm tra điểm nối xin quyền của OS.

**Nghiệm thu**

- [ ] Mỗi target baseline có gói thử khởi động core khi thiếu Go toolchain. Có kết quả thực tế cho quyền, sandbox và tray, cùng phiên bản OS tối thiểu.

**Xác minh**

- [ ] Chạy build debug từng OS; kiểm tra binary, target triple, thoát app và đường yêu cầu quyền bằng fixture.

- **Phụ thuộc** 02
- **Tệp dự kiến** `scripts/build-sidecar.mjs`, `src-tauri/tauri.conf.json`, `.github/workflows/ci.yml`, `docs/platform-matrix.md`
- **Quy mô** M (4 tệp dự kiến)

### Checkpoint sau task 03

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Chạy app thử từ gói cài trên ba OS. Ghi kết quả bắt buộc cho IPC, vòng đời sidecar, nâng quyền và phiên bản OS tối thiểu.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 2 — Danh sách cổng

### Task 04 — Hiển thị cổng trên Linux

- [ ] Hoàn thành

Xây nguồn listen socket và process Linux, snapshot nền và màn hình Ports JavaScript đầu tiên.

**Nghiệm thu**

- [ ] Listener IPv4/IPv6 xuất hiện với PID nếu khả dụng; tìm kiếm, sắp xếp, nhóm family và refresh chạy qua UI. Lấy mẫu chỉ có một nơi.

**Xác minh**

- [ ] Chạy go -C backend test ./internal/ports -race; mở listener mẫu và theo dõi từ cửa sổ Tauri.

- **Phụ thuộc** 02, 03
- **Tệp dự kiến** `backend/internal/ports/source_linux.go`, `backend/internal/ports/snapshot.go`, `backend/internal/ports/snapshot_test.go`, `src/features/ports/Ports.jsx`, `src/api/ports.js`
- **Quy mô** M (5 tệp dự kiến)

### Task 05 — Đọc cổng trên macOS

- [ ] Hoàn thành

Nối nguồn dữ liệu macOS vào cùng màn hình Ports.

**Nghiệm thu**

- [ ] Đối chiếu IPv4/IPv6, process family, đường dẫn app hoặc project nếu đọc được và trạng thái thiếu metadata.

**Xác minh**

- [ ] Chạy test module ports trên macOS; đối chiếu các listener mẫu với công cụ hệ thống.

- **Phụ thuộc** 04
- **Tệp dự kiến** `backend/internal/ports/source_darwin.go`, `backend/internal/ports/source_darwin_test.go`, `backend/internal/ports/testdata/darwin.txt`
- **Quy mô** M (3 tệp dự kiến)

### Task 06 — Đọc cổng trên Windows

- [ ] Hoàn thành

Nối nguồn dữ liệu Windows và chuẩn hóa endpoint vào cùng màn hình.

**Nghiệm thu**

- [ ] Danh sách phân biệt wildcard, IPv4 và IPv6. PID và trạng thái quyền khớp fixture Windows.

**Xác minh**

- [ ] Chạy test module ports trên Windows; thử một listener mẫu và kiểm tra app không nháy cửa sổ console.

- **Phụ thuộc** 04
- **Tệp dự kiến** `backend/internal/ports/source_windows.go`, `backend/internal/ports/source_windows_test.go`, `backend/internal/ports/testdata/windows.txt`
- **Quy mô** M (3 tệp dự kiến)

### Checkpoint sau task 06

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Mở app thật trên ba OS, mở rồi đóng listener mẫu, kiểm tra snapshot, filter và trường hợp thiếu metadata.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 3 — Quản lý process

### Task 07 — Xem chi tiết process

- [ ] Hoàn thành

Viết truy vấn đọc theo yêu cầu cho cây process, file model, tài nguyên, lệnh và đường dẫn.

**Nghiệm thu**

- [ ] Chi tiết khớp PID đang chọn; bảng vẫn hoạt động khi process thoát hoặc quyền đọc không đủ.

**Xác minh**

- [ ] Chạy test module process; mở chi tiết process fixture và thoát nó trong lúc đang xem.

- **Phụ thuộc** 05, 06
- **Tệp dự kiến** `backend/internal/process/detail.go`, `backend/internal/process/detail_test.go`, `src/features/ports/ProcessDetail.jsx`, `src/api/process.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 08 — Dừng process đã xác nhận

- [ ] Hoàn thành

Nối hành động dừng đơn và dừng theo family từ UI sang adapter Go.

**Nghiệm thu**

- [ ] Dialog hiển thị mục sẽ dừng; hủy giữ fixture chạy; PID đổi không bị dừng và kết quả tách mục thành công/thất bại.

**Xác minh**

- [ ] Chạy test contract dừng với process con tự tạo trên từng OS; thử hủy và dừng từ cửa sổ.

- **Phụ thuộc** 03, 07
- **Tệp dự kiến** `backend/internal/process/stop.go`, `backend/internal/process/stop_test.go`, `src/features/ports/ConfirmStop.jsx`, `src/api/process.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 09 — Fast Kill theo nhóm runtime

- [ ] Hoàn thành

Viết lại phân loại rủi ro, sweep chạy theo yêu cầu và bước xin quyền cho các mục bị từ chối.

**Nghiệm thu**

- [ ] Sweep liệt kê mục tiêu và cảnh báo trước khi chạy; người dùng có thể hủy yêu cầu quyền, kết quả từng mục vẫn rõ ràng.

**Xác minh**

- [ ] Chạy fixture cho DB/editor/service, deny/cancel/partial-success với adapter giả. Thử prompt và fixture vô hại trên ba OS.

- **Phụ thuộc** 03, 08
- **Tệp dự kiến** `backend/internal/process/batch.go`, `backend/internal/process/batch_test.go`, `src-tauri/src/privilege.rs`, `src/features/ports/FastKill.jsx`, `src/api/process.js`
- **Quy mô** M (5 tệp dự kiến)

### Checkpoint sau task 09

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Chạy bình thường các luồng xem chi tiết, dừng process và Fast Kill trên fixture. Kiểm tra hủy xác nhận, PID đổi và kết quả từng mục.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 4 — Quan sát hệ thống

### Task 10 — Theo dõi lịch sử cổng

- [ ] Hoàn thành

Tính diff snapshot trong Go; nối trang history, filter và thao tác xóa.

**Nghiệm thu**

- [ ] Sự kiện open/close/takeover đúng với fixtures, kể cả lúc cửa sổ ẩn. Giới hạn dữ liệu theo phiên và xóa phản ánh ngay trên UI.

**Xác minh**

- [ ] Chạy test history với đồng hồ giả; mở/đóng listener thật khi cửa sổ ẩn và mở lại trang History.

- **Phụ thuộc** 04, 06
- **Tệp dự kiến** `backend/internal/ports/history.go`, `backend/internal/ports/history_test.go`, `src/features/history/History.jsx`, `src/api/history.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 11 — Xem dashboard tài nguyên

- [ ] Hoàn thành

Cung cấp snapshot CPU/RAM/đĩa/GPU và lịch sử ngắn cho dashboard.

**Nghiệm thu**

- [ ] CPU có baseline hai mẫu; đồ thị và snapshot khớp; tắt đĩa/GPU dừng thu thập; chỉ số vắng hiển thị riêng với 0.

**Xác minh**

- [ ] Chạy test metrics với đồng hồ và probe giả; kiểm tra dashboard trên mỗi OS đã có nguồn metrics.

- **Phụ thuộc** 05, 06
- **Tệp dự kiến** `backend/internal/metrics/sampler.go`, `backend/internal/metrics/sampler_test.go`, `backend/internal/metrics/probes.go`, `src/features/dashboard/Dashboard.jsx`, `src/api/metrics.js`
- **Quy mô** M (5 tệp dự kiến)

### Task 12 — Nhận diện AI tools

- [ ] Hoàn thành

Phân loại từ thông tin process sẵn có và hiển thị cả công cụ không listen port.

**Nghiệm thu**

- [ ] Fixture phân biệt tool AI với process thường; detail và cảnh báo dừng hiển thị nhất quán; tab ẩn không yêu cầu quét riêng.

**Xác minh**

- [ ] Chạy test phân loại argv/project/model và kiểm tra fixture có/không cổng từ UI.

- **Phụ thuộc** 07, 09
- **Tệp dự kiến** `backend/internal/aitools/tools.go`, `backend/internal/aitools/tools_test.go`, `src/features/ai/AITools.jsx`, `src/api/ai.js`
- **Quy mô** M (4 tệp dự kiến)

### Checkpoint sau task 12

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] So lại lịch sử, dashboard và phân loại AI với baseline. Đếm nguồn lấy mẫu khi UI chạy và khi dashboard ẩn.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 5 — Docker

### Task 13 — Duyệt Docker cục bộ

- [ ] Hoàn thành

Hiển thị container, Compose group, filter và cổng publish.

**Nghiệm thu**

- [ ] Local context hiển thị running/stopped và port publish; remote context được nhận diện; Docker tắt có thông báo rõ.

**Xác minh**

- [ ] Chạy fixture parser và context; mở tab với daemon chạy, tắt và context remote.

- **Phụ thuộc** 02, 04
- **Tệp dự kiến** `backend/internal/docker/list.go`, `backend/internal/docker/list_test.go`, `src/features/docker/Docker.jsx`, `src/api/docker.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 14 — Điều khiển container Docker

- [ ] Hoàn thành

Nối start/stop/restart và phần detail gồm port và stats.

**Nghiệm thu**

- [ ] Hành động chỉ nhắm ID container được chọn; danh sách đồng bộ sau thao tác; chỉ endpoint publish cục bộ hợp lệ được mở.

**Xác minh**

- [ ] Chạy test module Docker cho ID, stats và endpoint; thử với container dùng riêng cho test.

- **Phụ thuộc** 13
- **Tệp dự kiến** `backend/internal/docker/actions.go`, `backend/internal/docker/actions_test.go`, `src/features/docker/ContainerDetail.jsx`, `src/api/docker.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 15 — Theo dõi Docker theo thời gian thực

- [ ] Hoàn thành

Đưa event đổi trạng thái và log không giới hạn phiên qua stream có bộ đệm hữu hạn.

**Nghiệm thu**

- [ ] UI thoát view, ẩn cửa sổ hoặc reload thì stream liên quan dừng. Mở lại nhận snapshot đúng, thứ tự log ổn và dòng quá dài được giới hạn.

**Xác minh**

- [ ] Chạy test chế độ consumer chậm/hủy; quan sát số process streams khi ẩn, hiện và thoát view.

- **Phụ thuộc** 13, 14
- **Tệp dự kiến** `backend/internal/docker/streams.go`, `backend/internal/docker/streams_test.go`, `src-tauri/src/streams.rs`, `src/features/docker/ContainerLogs.jsx`, `src/api/docker.js`
- **Quy mô** M (5 tệp dự kiến)

### Checkpoint sau task 15

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Thử Docker chạy, Docker tắt và context từ xa. Thoát tab giữa lúc stream, sau đó mở lại và kiểm tra số tiến trình con.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 6 — Thiết bị và runtime

### Task 16 — Quản lý Android AVD

- [ ] Hoàn thành

Tạo luồng liệt kê, khởi động, dừng, restart và reset từ trang Devices.

**Nghiệm thu**

- [ ] ADB/emulator vắng hiển thị rõ. Mục tiêu reset được xác nhận và dùng đúng AVD/serial; danh sách cập nhật sau hành động.

**Xác minh**

- [ ] Chạy test module Android với CLI giả; thử trên AVD dùng riêng, gồm hủy reset.

- **Phụ thuộc** 02, 04
- **Tệp dự kiến** `backend/internal/devices/android.go`, `backend/internal/devices/android_test.go`, `src/features/devices/AndroidDevices.jsx`, `src/api/devices.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 17 — Quản lý iOS Simulator

- [ ] Hoàn thành

Nối luồng liệt kê, boot, shutdown, restart và erase bằng adapter macOS.

**Nghiệm thu**

- [ ] Thiếu Xcode có trạng thái rõ; erase có xác nhận; Windows/Linux ẩn khả năng không hỗ trợ.

**Xác minh**

- [ ] Chạy fixture simctl; thử simulator riêng trên macOS và kiểm tra hiển thị trên Linux/Windows.

- **Phụ thuộc** 02, 04
- **Tệp dự kiến** `backend/internal/devices/ios.go`, `backend/internal/devices/ios_test.go`, `src/features/devices/IOSDevices.jsx`, `src/api/devices.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 18 — Quản lý runtime cục bộ

- [ ] Hoàn thành

Hiển thị các thao tác hiện có cho Ollama và JVM daemon trong trang Devices.

**Nghiệm thu**

- [ ] Model/daemon đang chạy hiện đúng; thao tác baseline phản ánh trạng thái mới, thiếu Ollama hoặc JVM không ảnh hưởng phần khác.

**Xác minh**

- [ ] Chạy fixtures danh sách và hành động; smoke test trên máy có Ollama/JVM.

- **Phụ thuộc** 07, 08
- **Tệp dự kiến** `backend/internal/runtimes/list.go`, `backend/internal/runtimes/list_test.go`, `src/features/devices/LocalRuntimes.jsx`, `src/api/runtimes.js`
- **Quy mô** M (4 tệp dự kiến)

### Checkpoint sau task 18

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Thử một Android AVD, một iOS simulator trên macOS, và máy có Ollama hoặc JVM. Ghi hành vi khi thiếu SDK.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 7 — Tích hợp desktop

### Task 19 — Chạy ứng dụng từ tray

- [ ] Hoàn thành

Nối menu native với cache Go, luồng hiện/ẩn/thoát và tùy chọn start at login.

**Nghiệm thu**

- [ ] Menu có trạng thái, port và device khả dụng; thao tác dừng mở xác nhận; UI vẫn mở được sau khi ẩn và thoát thực sự khi tắt tray.

**Xác minh**

- [ ] Thử tray native trên từng OS, gồm start at login, tắt tray, quit và tự khởi động lại qua phiên OS.

- **Phụ thuộc** 09, 11, 16, 17
- **Tệp dự kiến** `src-tauri/src/tray.rs`, `src-tauri/src/menu.rs`, `src-tauri/src/lib.rs`, `src/features/settings/DesktopSettings.jsx`
- **Quy mô** M (4 tệp dự kiến)

### Task 20 — Xem log thiết bị

- [ ] Hoàn thành

Viết lại stream adb logcat/simctl log cho trang Logs.

**Nghiệm thu**

- [ ] Người dùng chọn nguồn, lọc và tạm dừng xem; đổi thiết bị hoặc thoát view hủy stream tương ứng.

**Xác minh**

- [ ] Chạy test hủy/log lỗi với CLI giả; bật log trên AVD và simulator mẫu.

- **Phụ thuộc** 15, 16, 17
- **Tệp dự kiến** `backend/internal/devices/logs.go`, `backend/internal/devices/logs_test.go`, `src/features/logs/DeviceLogs.jsx`, `src/api/devices.js`
- **Quy mô** M (4 tệp dự kiến)

### Task 21 — Xuất snapshot và log

- [ ] Hoàn thành

Viết Go exporter cho danh sách cổng JSON/CSV và log thiết bị.

**Nghiệm thu**

- [ ] CSV giữ số cột và quoting, JSON đúng snapshot được chọn, đường dẫn xuất báo về UI; tên đầu vào không thoát thư mục đích.

**Xác minh**

- [ ] Chạy fixture CSV, JSON, Unicode và đường dẫn; mở file xuất thật từ UI.

- **Phụ thuộc** 04, 20
- **Tệp dự kiến** `backend/internal/export/export.go`, `backend/internal/export/export_test.go`, `src/features/ports/ExportSnapshot.jsx`, `src/features/logs/ExportLogs.jsx`, `src/api/export.js`
- **Quy mô** M (5 tệp dự kiến)

### Checkpoint sau task 21

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Kiểm tra đóng/mở từ tray, start at login, log thiết bị và các file xuất.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 8 — Parity giao diện

### Task 22 — Mang thiết lập sang UI mới

- [ ] Hoàn thành

Viết lại settings, profile và saved filters; nhập dữ liệu WebView của phiên bản hiện tại.

**Nghiệm thu**

- [ ] Nhập một lần, giữ false và 0 hợp lệ, ưu tiên dữ liệu mới đã có; hỏng hoặc thiếu config vẫn khởi động với mặc định; kho cũ dùng được khi quay lại.

**Xác minh**

- [ ] Chạy test migration bằng npm run check; nâng cấp trên hồ sơ thử có theme, filters, presets, locale và tray đã chỉnh.

- **Phụ thuộc** 19, 21
- **Tệp dự kiến** `src/features/settings/Settings.jsx`, `src/features/settings/preferences.js`, `scripts/preferences.test.mjs`, `src/features/ports/Profiles.jsx`
- **Quy mô** M (4 tệp dự kiến)

### Task 23 — Khôi phục bản địa hóa

- [ ] Hoàn thành

Lắp registry locale và kiểm tra placeholder cho 28 ngôn ngữ của baseline, bao gồm menu native.

**Nghiệm thu**

- [ ] English fallback, lang/dir và placeholder hoạt động; menu đổi ngôn ngữ cùng cửa sổ; dữ liệu máy và cổng đọc đúng trong RTL.

**Xác minh**

- [ ] Chạy npm run check; thử tiếng Việt, tiếng Thổ Nhĩ Kỳ và một ngôn ngữ RTL trong WebView.

- **Phụ thuộc** 19, 22
- **Tệp dự kiến** `src/i18n/index.js`, `src/i18n/catalog.js`, `src-tauri/src/i18n.rs`, `scripts/check.mjs`
- **Quy mô** M (4 tệp dự kiến)

### Task 24 — Nghiệm thu tương tác giao diện

- [ ] Hoàn thành

Đối chiếu thiết kế mới với thao tác baseline, phím tắt, focus, kích thước nhỏ và trạng thái rỗng/lỗi.

**Nghiệm thu**

- [ ] Ma trận parity có kết quả cho mọi luồng UI. Phím tắt, focus dialog và điều hướng bằng bàn phím hoạt động ngoài harness.

**Xác minh**

- [ ] Chạy npm run check và npm run build; smoke test luồng trong WebView ở độ rộng nhỏ và desktop.

- **Phụ thuộc** 10, 11, 12, 15, 18, 21, 22, 23
- **Tệp dự kiến** `docs/parity.md`, `src/styles/app.css`, `src/ui/shortcuts.js`, `src/ui/dialog.js`
- **Quy mô** M (4 tệp dự kiến)

### Checkpoint sau task 24

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Đối chiếu manifest hành vi. Kiểm tra nâng cấp thiết lập, bàn phím, 28 locale và ít nhất một locale RTL ở cửa sổ thật.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.

## Giai đoạn 9 — Phát hành

### Task 25 — Dựng bộ cài ứng viên

- [ ] Hoàn thành

Mở rộng CI để kiểm tra Go/JS/Rust, build binary theo target và tạo artifact ứng viên.

**Nghiệm thu**

- [ ] Ma trận gồm Linux, Windows, macOS Intel và Apple Silicon theo đích baseline. Kiểm tra binary Go, logo, bundle ID và MIT trong từng gói dự kiến phát hành.

**Xác minh**

- [ ] Chạy pipeline ứng viên; cài thử trên máy không có Go, kiểm tra smoke test và trích LICENSE từ gói.

- **Phụ thuộc** 03, 24
- **Tệp dự kiến** `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `scripts/build-sidecar.mjs`, `scripts/verify-bundle.mjs`, `src-tauri/tauri.conf.json`
- **Quy mô** M (5 tệp dự kiến)

### Task 26 — Tắt đường chạy nghiệp vụ Rust cũ

- [ ] Hoàn thành

Chuyển entry point chính sang ứng viên Go/JS khi đủ parity. Gỡ đăng ký entry point Rust nghiệp vụ và bỏ module/lib đã hết tham chiếu theo cụm nhỏ.

**Nghiệm thu**

- [ ] Bản ứng viên chỉ chạy nghiệp vụ qua Go; build JS không còn nối với UI TSX cũ; baseline vẫn khôi phục được từ 547b30f.

**Xác minh**

- [ ] Tìm tham chiếu đường cũ, chạy các test và mở app từ bản cài mới. Chia riêng từng cụm dọn file nếu vượt năm tệp.

- **Phụ thuộc** 24, 25
- **Tệp dự kiến** `src-tauri/src/lib.rs`, `src-tauri/Cargo.toml`, `index.html`, `package.json`, `docs/parity.md`
- **Quy mô** M (5 tệp dự kiến)

### Task 27 — Duyệt bản phát hành Go

- [ ] Hoàn thành

Chuẩn hóa tài liệu build, hướng dẫn nâng cấp và ghi nhận bộ cài cuối để review.

**Nghiệm thu**

- [ ] Install mới, nâng cấp và quay về bản baseline đã được smoke test; các format gói đối chiếu LICENSE và có kết quả theo OS.

**Xác minh**

- [ ] Chạy task build release trên CI, kiểm tra artifact và ghi kết quả review trước khi phát hành.

- **Phụ thuộc** 26
- **Tệp dự kiến** `README.md`, `CLAUDE.md`, `CHANGELOG.md`, `docs/platform-matrix.md`
- **Quy mô** M (4 tệp dự kiến)

### Checkpoint sau task 27

- [ ] Kiểm tra của ba task pass và bản ứng viên build được.
- [ ] Mở và nâng cấp từ bộ cài trên từng target đã chốt. Kiểm tra nội dung LICENSE, định danh, binary Go và đường quay lại baseline.
- [ ] Review kết quả mốc trước khi chuyển giai đoạn.
