# Kế hoạch viết lại PortBeacon bằng Go, Tauri và JavaScript

## Mục tiêu

Viết mới backend Go và giao diện JavaScript dựa trên các luồng sử dụng của PortBeacon hiện tại. Bản ở commit `547b30f` là mốc đối chiếu hành vi. Giữ thương hiệu PortBeacon, logo Beacon P, bundle ID `com.dorriss.portbeacon` và đích desktop Linux, macOS, Windows. Ghi nguồn portiye trong README và đưa nguyên văn MIT cùng copyright Mustafa Savul vào repo lẫn bộ cài.

Nguồn đối chiếu trong repo gồm [README](../README.md), [kiến trúc hiện tại](../CLAUDE.md), [các lệnh native](../src-tauri/src/lib.rs), [giao diện hiện tại](../src/App.tsx) và [ma trận đóng gói](../.github/workflows/release.yml). Checklist triển khai ở [todo.md](todo.md).

## Kiến trúc

```mermaid
flowchart LR
    A["WebView · React JSX và CSS mới"] -->|"Tauri invoke"| B["Tauri · Rust"]
    B -->|"JSON theo dòng qua stdin / stdout"| C["Go · một tiến trình con"]
    C --> D["Adapter Linux, macOS, Windows"]
    C --> E["Docker, Android SDK, Xcode, Ollama, JVM"]
    C -->|"Kết quả, sự kiện và stream"| B
    B -->|"Event hoặc Channel"| A
    B --> F["Tray, menu, autostart và tích hợp desktop"]
```

- **Go** sở hữu logic sản phẩm, model dữ liệu, lấy mẫu, cache, lịch sử phiên, các bộ điều hợp hệ điều hành, kiểm tra trước thao tác và xuất dữ liệu. Một nguồn snapshot phục vụ cả UI và tray. Lấy mẫu cổng, chỉ số và tích hợp ngoài theo nhịp riêng. Thiếu SDK hoặc chỉ số thì trả trạng thái khả dụng rõ ràng. Không lấy mẫu phần người dùng đã tắt.
- **Rust/Tauri** sở hữu vòng đời ứng dụng, cửa sổ, tray, quyền gọi lệnh, chọn đường dẫn hệ điều hành và quản lý sidecar. Đóng gói binary Go bằng `externalBin`, đặt hậu tố theo target triple của từng bộ cài, chạy cùng quyền thông thường với app. [Tài liệu sidecar Tauri](https://v2.tauri.app/develop/sidecar/)
- **JavaScript** dùng React JSX + Vite làm mặc định đề xuất, xây mới bố cục, component và luồng tương tác. JS gọi các lệnh Tauri có tên cố định. Sự kiện trạng thái dùng event, stream log dùng channel riêng. [Tài liệu event và channel của Tauri](https://v2.tauri.app/develop/calling-frontend/)
- **Hợp đồng IPC** có phiên bản, ID tương quan, kết quả hoặc mã lỗi, giới hạn kích thước, thời hạn và hủy stream. `stdout` dành cho giao thức, `stderr` dành cho chẩn đoán. Tiến trình Go chỉ nhận yêu cầu qua pipe kế thừa, không mở cổng HTTP. Khi core dừng, UI báo mất kết nối, hợp đồng làm mới snapshot khi kết nối lại và thao tác thay đổi trạng thái chỉ được thử lại theo yêu cầu mới của người dùng.
- **Dữ liệu** giữ lịch sử trong phiên theo hành vi baseline. Nhập một lần các thiết lập WebView từ tiền tố `portiye:` khi có sẵn trong cùng origin, ưu tiên giá trị mới đã có và giữ nguyên kho cũ để quay lại. Trạng thái start at login lấy từ OS. Viết fixture từ dữ liệu mẫu, không đưa PID, log hay đường dẫn cá nhân vào repo.
- **Ranh giới thao tác** giữ xác nhận trước khi dừng process, reset thiết bị hoặc thao tác có tác động tương đương baseline. Xác minh danh tính process ngay trước khi thao tác, báo kết quả theo từng mục và chỉ nâng quyền cho yêu cầu đã xác nhận. Dùng tài nguyên fixture do bộ kiểm thử tạo cho các ca thực thi.

## Thứ tự và phụ thuộc

1. **Baseline và khả thi, 01–03.** Kiểm kê parity rồi mở app JavaScript nói chuyện với Go. Kiểm tra sớm bản đóng gói và rủi ro quyền theo OS.
2. **Vòng đọc, 04–06.** Đọc cổng trên Linux trước, rồi macOS và Windows. Cùng một màn hình hoạt động ở cả ba OS.
3. **Luồng process, 07–09.** Chi tiết → dừng thường → hồ sơ quét, cảnh báo và xin quyền nâng cao.
4. **Hoạt động hệ thống, 10–12.** Lịch sử, dashboard, chỉ số GPU và AI.
5. **Luồng Docker, 13–15.** Khám phá → quản lý → stream có vòng đời rõ ràng.
6. **SDK và runtime, 16–18.** Android, iOS, Ollama và JVM. Các nhánh tích hợp độc lập sau khi luồng đọc hoàn tất.
7. **Desktop, 19–21.** Tray và start at login, log thiết bị, xuất dữ liệu.
8. **Thiết lập và ngôn ngữ, 22–24.** Nhập thiết lập, UI bản địa hóa và kiểm tra parity.
9. **Chuyển bản phát hành, 25–27.** Build ứng viên trên ma trận, bỏ backend nghiệp vụ cũ khi parity đạt, nghiệm thu bộ cài cuối.

Mỗi nhóm có checkpoint sau ba task. Bản hiện tại tiếp tục chạy trong lúc xây ứng viên trên nhánh triển khai. Hai ứng viên có thể dùng cùng bundle ID khi kiểm tra nâng cấp tuần tự. Các smoke test còn lại chạy với hồ sơ OS hoặc môi trường thử độc lập để tránh xung đột dữ liệu.

## Rủi ro và quyết định lúc triển khai

| Rủi ro | Cách xử lý |
|---|---|
| Thấy cổng nhưng thiếu metadata do quyền, process thoát hoặc PID tái sử dụng | Trả kết quả một phần có trạng thái rõ ràng. Fixture cho IPv4, IPv6, nhiều socket, process thoát và PID tái sử dụng. |
| Hành vi native khác giữa Windows, Linux và macOS | Thử đóng gói và quyền ngay trong task 03. Chốt bộ điều hợp thực tế ở 04–06 và kiểm tra GUI trên máy/VM thật ở các checkpoint tương ứng. |
| Sidecar hỏng hoặc consumer đọc stream chậm | Đặt giới hạn bộ đệm và thời hạn, giải phóng stream khi mất consumer, hiển thị lỗi và khôi phục snapshot có kiểm thử. |
| Khó đo GPU hoặc SDK vắng mặt | Kiểm tra khả năng lúc chạy. Trạng thái không hỗ trợ, không khả dụng hoặc bị tắt hiển thị riêng với giá trị 0. |
| Đổi UI làm hụt hành vi | Baseline liệt kê từng thao tác, quyền, khác biệt OS và các trạng thái trống/lỗi. Mỗi task kiểm tra luồng thật qua màn hình hoặc tray. |
| Bộ cài thiếu binary hoặc MIT notice | Giải nén hoặc kiểm tra payload của mỗi định dạng phát hành. Đối chiếu notice với `LICENSE` và chạy thử bản cài trên môi trường thiếu Go toolchain. |

Các lựa chọn cần chốt bằng thử nghiệm gồm nguồn dữ liệu cổng và metadata của từng OS, phương án hiển thị hộp thoại nâng quyền, khả năng tray theo desktop Linux, và danh sách phiên bản OS tối thiểu phù hợp với bộ cài baseline. Các lựa chọn này thuộc mốc 03–06 và phải được ghi trong kết quả kiểm thử.

## Điều kiện hoàn tất

- Các luồng của bản hiện tại có kết quả parity theo từng OS, kèm lý do kỹ thuật cho tính năng vốn phụ thuộc phần cứng hoặc SDK.
- Kiểm tra Go, build giao diện, kiểm tra shell Rust/Tauri và smoke test bộ cài đều chạy thành công theo ma trận đã chốt.
- Go sở hữu logic nghiệp vụ. Shell Rust phục vụ vòng đời, giao tiếp và tích hợp desktop. UI mới dùng JavaScript.
- Bộ cài khởi động được không cần cài Go riêng. Nâng cấp giữ thiết lập hiện có, gói phát hành giữ notice MIT và người dùng có đường quay lại bản baseline nếu cần.
- Review kế hoạch trước khi bắt đầu và review parity trước khi thay đường phát hành chính.
