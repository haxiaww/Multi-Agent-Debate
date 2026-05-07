# EpiDebate: Phá vỡ Martingale trong Multi-Agent Debate thông qua Đa dạng Nhận thức luận và Topology Phân tán Theo Pha

**Loại tài liệu:** Research Proposal
**Venue mục tiêu:** NeurIPS 2026 (primary) · ICML 2026 (backup) · JAIR (journal extension)
**Infrastructure:** Temporal.io · OpenHands · LiteLLM · Nemotron Family
**Ngày:** Tháng 3, 2026

---

## Mục lục

1. [Bối cảnh và Vấn đề](#1-bối-cảnh-và-vấn-đề)
   - [1.1 Multi-Agent Debate là gì và tại sao nó quan trọng](#11-multi-agent-debate-là-gì-và-tại-sao-nó-quan-trọng)
   - [1.2 Giới hạn Toán học: MAD là một Martingale](#12-giới-hạn-toán-học-mad-là-một-martingale)
   - [1.3 Bốn Khoảng Trống Chưa được Giải quyết Đồng thời](#13-bốn-khoảng-trống-chưa-được-giải-quyết-đồng-thời)
2. [Đóng góp Khoa học](#2-đóng-góp-khoa-học)
3. [Nền tảng Lý thuyết](#3-nền-tảng-lý-thuyết)
   - [3.1 Bayesian Update Model trong MAD](#31-bayesian-update-model-trong-mad)
   - [3.2 Ensemble Diversity Theory](#32-ensemble-diversity-theory)
   - [3.3 Điều kiện Phá vỡ Martingale](#33-điều-kiện-phá-vỡ-martingale)
   - [3.4 Reasoning Approach Diversity (RAD)](#34-reasoning-approach-diversity-rad)
4. [Kiến trúc EpiDebate](#4-kiến-trúc-epidebate)
   - [4.1 Ba Nguyên lý Thiết kế](#41-ba-nguyên-lý-thiết-kế)
   - [4.2 Năm Lớp Xử lý](#42-năm-lớp-xử-lý)
   - [4.3 Mười bảy Frameworks như Epistemic Roles](#43-mười-bảy-frameworks-như-epistemic-roles)
5. [Topology: Landscape, Gap, và Đề xuất EDWS](#5-topology-landscape-gap-và-đề-xuất-edws)
   - [5.1 Taxonomy Topology Hiện tại](#51-taxonomy-topology-hiện-tại)
   - [5.2 Gap Chính: Topology cho Diverse Epistemological Agents](#52-gap-chính-topology-cho-diverse-epistemological-agents)
   - [5.3 Epistemic Distance-Weighted Sparse (EDWS)](#53-epistemic-distance-weighted-sparse-edws)
   - [5.4 Phase-Specific Topology — Đóng góp Kiến trúc Chính](#54-phase-specific-topology--đóng-góp-kiến-trúc-chính)
6. [Chống Sycophancy: Taxonomy và Mitigations](#6-chống-sycophancy-taxonomy-và-mitigations)
   - [Type 1 — Identity-Driven Sycophancy](#type-1--identity-driven-sycophancy)
   - [Type 2 — Majority-Driven Sycophancy](#type-2--majority-driven-sycophancy)
   - [Type 3 — Pressure-Driven Sycophancy](#type-3--pressure-driven-sycophancy)
   - [Type 4 — Temporal-Drift Sycophancy](#type-4--temporal-drift-sycophancy)
7. [Thiết kế Experiment](#7-thiết-kế-experiment)
   - [7.1 Research Questions](#71-research-questions)
   - [7.2 Datasets](#72-datasets)
   - [7.3 Baselines](#73-baselines)
   - [7.4 Ablation Matrix về Topology](#74-ablation-matrix-về-topology)
   - [7.5 Metrics](#75-metrics)
   - [7.6 Statistical Rigor](#76-statistical-rigor)
   - [7.7 Human Evaluation](#77-human-evaluation)
8. [Infrastructure Research](#8-infrastructure-research)
9. [Vị trí trong Literature và Đánh giá Novelty](#9-vị-trí-trong-literature-và-đánh-giá-novelty)
10. [Kế hoạch Thực hiện và Tài nguyên](#10-kế-hoạch-thực-hiện-và-tài-nguyên)
11. [Tài liệu Tham khảo](#11-tài-liệu-tham-khảo)

---

## 1. Bối cảnh và Vấn đề

### 1.1 Multi-Agent Debate là gì và tại sao nó quan trọng

**Multi-Agent Debate (MAD)** là một paradigm suy luận trong đó nhiều LLM agents cùng nhận một câu hỏi, mỗi agent tạo ra câu trả lời độc lập, sau đó các agents đọc câu trả lời của nhau và cập nhật quan điểm qua nhiều vòng (*rounds*). Mục tiêu là khai thác *collective reasoning* — lập luận tập thể — để đạt chất lượng tốt hơn bất kỳ agent đơn lẻ nào.

MAD nổi lên như một hướng hứa hẹn cho *test-time compute scaling*: thay vì đầu tư vào model lớn hơn trong quá trình training, ta dùng thêm compute khi inference bằng cách chạy nhiều agents tranh luận. Du et al. (2023) là paper khai sinh lĩnh vực này, và kể từ đó đã có hàng chục công trình cải tiến về thiết kế vai trò agent, chiến lược prompting, và phương thức tổng hợp kết quả.

### 1.2 Giới hạn Toán học: MAD là một Martingale

Tuy nhiên, **NeurIPS 2025 Spotlight** (OpenReview: iUjGNJzrF1) tiết lộ một giới hạn nền tảng bằng công cụ toán học.

**Martingale là gì?** Trong lý thuyết xác suất, một chuỗi ngẫu nhiên {X_t}_{t ≥ 0} được gọi là martingale nếu kỳ vọng của giá trị tiếp theo — cho dù biết toàn bộ lịch sử F_t — vẫn bằng đúng giá trị hiện tại:

> E[X_{t+1} | F_t] = X_t

Nói theo ngôn ngữ thông thường: martingale là một trò chơi *công bằng* — không có chiến lược nào giúp bạn kỳ vọng thắng thêm. Mỗi bước không tốt hơn cũng không tệ hơn về kỳ vọng so với bước trước.

**Ứng dụng vào MAD:** Gọi B_t^i ∈ [0, 1] là *belief* của agent i tại round t — tức là xác suất agent đó assign cho đáp án đúng. NeurIPS 2025 Spotlight chứng minh rằng dưới hai điều kiện chuẩn, chuỗi {B_t^i} là martingale, dẫn đến hệ quả: **debate thông thường không thể cải thiện kỳ vọng độ chính xác so với majority voting đơn giản.** Nhiều accuracy gains được báo cáo trước đây thực chất quy về resampling, không phải về chất lượng của quá trình tranh luận.

Hai điều kiện chuẩn tạo ra martingale là:

- **Điều kiện 1 — Symmetric update:** Mọi agent có ảnh hưởng ngang nhau lên agent khác. Không có mechanism ưu tiên proposals chất lượng cao hơn.
- **Điều kiện 2 — Identically distributed priors:** Mọi agent về cơ bản là như nhau — chỉ khác nhau ở nhiễu ngẫu nhiên, không phải ở cấu trúc tư duy.

**EpiDebate được thiết kế để vi phạm có chủ đích cả hai điều kiện này.** Mỗi vi phạm tương ứng với một can thiệp kiến trúc cụ thể, được justify bởi lý thuyết và kiểm chứng bởi experiment.

### 1.3 Bốn Khoảng Trống Chưa được Giải quyết Đồng thời

Nhìn lại toàn bộ literature MAD, bốn vấn đề sau chưa có paper nào giải quyết *cùng lúc*:

**Khoảng trống 1 — Agents đồng nhất về reasoning approach.** Tất cả MAD systems hiện tại dùng agents chỉ khác nhau ở random seed, temperature, hoặc prompting style. Paper gần nhất — DMAD (ICLR 2025) — đa dạng hóa bằng *computational strategy* (Chain-of-Thought vs. Step-Back Prompting). Nhưng đây là *prompt diversity*, không phải *epistemological diversity*: tất cả agents vẫn dùng cùng một cấu trúc tư duy nền tảng. Nếu agents về cơ bản nghĩ giống nhau, debate chỉ là resampling — đúng như martingale dự đoán.

**Khoảng trống 2 — Topology một chiều cho toàn bộ quá trình.** Li et al. (EMNLP 2024) là paper đầu tiên nghiên cứu hệ thống topology trong MAD. CortexDebate (ACL 2025) tiến thêm với dynamic graph. Tuy nhiên, tất cả papers đều áp dụng *một topology cố định từ đầu đến cuối*, bất kể mỗi giai đoạn debate có mục tiêu hoàn toàn khác nhau.

**Khoảng trống 3 — Sycophancy chỉ được xử lý ở cấp prompt.** Sycophancy — hiện tượng agents thay đổi câu trả lời đúng dưới áp lực từ peers, không phải vì có lập luận mới — là failure mode nghiêm trọng nhất của MAD. CONSENSAGENT (ACL 2025) document vấn đề này nhưng chỉ dùng prompt tuning làm mitigation. Chưa có architectural solution.

**Khoảng trống 4 — Thiếu lý thuyết làm nền cho thiết kế.** Các papers MAD chủ yếu empirical: thử nghiệm rồi báo cáo kết quả mà không có framework lý thuyết giải thích *tại sao* một design tốt hơn design khác. Điều này khiến tiến bộ trở nên ad hoc.

---

## 2. Đóng góp Khoa học

EpiDebate đề xuất năm đóng góp độc lập — mỗi đóng góp có thể được reviewer đánh giá riêng biệt.

**Đóng góp 1 — Lý thuyết:** Chứng minh formal rằng kết hợp của (a) đa dạng nhận thức luận với KL divergence đủ lớn giữa các agents, (b) ẩn danh hóa identity trong phản biện, và (c) topology phân tán theo pha vi phạm cả hai điều kiện martingale. Corollary: EQM aggregation đạt MSE thấp hơn majority voting khi RAD vượt ngưỡng τ có thể derive từ information theory.

**Đóng góp 2 — Kiến trúc:** Đề xuất và kiểm chứng *Phase-Specific Topology* — topology thay đổi theo từng giai đoạn debate, điều chưa paper nào nghiên cứu. Cốt lõi là *Epistemic Distance-Weighted Sparse* (EDWS): kết nối agents có khoảng cách nhận thức luận lớn nhất — nghịch đảo có nguyên tắc của CortexDebate, được justify bởi ensemble diversity theory (Krogh & Vedelsby, 1995).

**Đóng góp 3 — Metric:** *Reasoning Approach Diversity* (RAD) — metric đầu tiên đo đa dạng về cách tiếp cận reasoning, phân biệt với lexical diversity của output. RAD tính volume của convex hull trong embedding space của reasoning traces.

**Đóng góp 4 — Taxonomy:** Phân loại bốn loại sycophancy đặc thù cho MAD, mỗi loại có trigger mechanism khác nhau và architectural mitigation tương ứng — thay vì xử lý sycophancy như một vấn đề đơn nhất ở cấp prompt.

**Đóng góp 5 — Empirical:** Benchmark đầu tiên so sánh hệ thống MAD với nhiều kích thước model trong *cùng một architecture family* (Nemotron v2 9B, v2 12B, v3 Nano 30B, v3 Super), cho phép phân tách effect của model capacity khỏi confounds về architecture và training methodology.

---

## 3. Nền tảng Lý thuyết

Phần này trình bày các công cụ lý thuyết làm nền cho *mọi* quyết định thiết kế của EpiDebate. Mỗi công cụ được giải thích từ intuition trước khi trình bày formal, để người đọc hiểu *tại sao* một component được thiết kế như vậy — không phải chỉ biết *cái gì*.

### 3.1 Bayesian Update Model trong MAD

Choi et al. (2025, arXiv:2510.07517) formalize quá trình debate như một Bayesian update rule. Tại round t, agent i cập nhật belief của mình dựa trên beliefs của các agents trong tập neighbor N(i):

> B_{t+1}^i = B_t^i + α · Σ_{j ∈ N(i)} [B_t^j − B_t^i]

Trong đó:

- B_t^i ∈ [0, 1] là xác suất agent i assign cho đáp án đúng tại round t
- α ∈ (0, 1) là learning rate — mức độ agent tin vào peers của mình
- N(i) là tập agents mà agent i đọc được, tức là **topology của debate**

**Topology ảnh hưởng thế nào?** Khi |N(i)| lớn (fully connected), update α·Σ[B_t^j − B_t^i] lớn, agents converge nhanh về mean. Khi |N(i)| nhỏ (sparse), update nhỏ hơn, agents deliberate lâu hơn trước khi đồng ý. Li et al. (EMNLP 2024) xác nhận empirically: sparse topology duy trì debate lâu hơn trước khi converge — và *longer effective debate tương quan với better reasoning quality*.

**Anonymization loại bỏ identity bias.** Khi agent biết identity của người đề xuất, công thức bị biến dạng: agent sẽ assign learning rate α_j > α cho một "authority framework" như First Principles — dù nội dung lập luận không warrant điều đó. Anonymization loại bỏ bias này, làm update equation phụ thuộc thuần túy vào nội dung.

### 3.2 Ensemble Diversity Theory

Krogh & Vedelsby (1995) chứng minh một identity cơ bản trong ensemble learning (*Bias-Variance-Diversity decomposition*):

> E_ensemble = Ē_individual − Diversity

Trong đó Diversity được đo bằng variance của predictions giữa các learners:

> Diversity = (1/N) · Σ_{i=1}^N (f_i(x) − f̄(x))²

**Ý nghĩa trực tiếp:** Để giảm lỗi tập thể, ta cần tăng diversity giữa các members — với điều kiện từng member đủ tốt. Nếu hai learners có predictions giống hệt nhau, việc thêm learner thứ hai không giảm ensemble error chút nào.

**Ứng dụng vào MAD:** Diversity trong MAD là disagreement về *reasoning approach*, không phải về output text. Nếu agent F10 (Bayesian) và F14 (Analogical) được kết nối với nhau nhưng có reasoning traces tương tự nhau trong embedding space, việc kết nối chúng không tăng Diversity — thậm chí còn gây confirmation bias. Topology tối ưu cần maximize Diversity bằng cách kết nối agents có *epistemic distance lớn nhất* — đây là nền tảng lý thuyết của EDWS.

### 3.3 Điều kiện Phá vỡ Martingale

Từ NeurIPS 2025 Spotlight: dưới hai điều kiện chuẩn (Điều kiện 1 và 2 ở Mục 1.2), E[B_{t+1}^i | F_t] = B_t^i — debate là martingale.

EpiDebate phá vỡ martingale bằng cách vi phạm cả hai điều kiện theo cách có cấu trúc:

**Vi phạm Điều kiện 2 (prior đồng nhất):** Mười bảy frameworks với epistemic constraints khác nhau đảm bảo KL(F_i ‖ F_j) > ε > 0 với mọi cặp i ≠ j. Các agents không identically distributed ở cấp structural — F10 (Bayesian) bắt buộc gán xác suất; F07 (First Principles) bắt buộc phá vỡ giả định. Đây không phải noise, mà là khác biệt về điều kiện hợp lệ của một claim.

**Vi phạm Điều kiện 1 (symmetric update):** Professor Adversarius với hard constraint "không được agree hoàn toàn" tạo *asymmetric update*: proposals chất lượng cao (EQM cao) có xác suất được retain cao hơn proposals chất lượng thấp. Update rule không còn là averaging — nó là selective pressure hướng về quality.

**Corollary:** EQM aggregation đạt MSE thấp hơn majority voting khi RAD > τ, với τ có thể derive từ information-theoretic effective channels framework.

### 3.4 Reasoning Approach Diversity (RAD)

**Tại sao cần metric mới?** Các metrics đa dạng hiện tại (n-gram diversity, BLEU, semantic similarity của output) đo sự khác nhau ở cấp *text surface*. Hai agents có thể dùng từ ngữ hoàn toàn khác nhau nhưng vẫn dùng cùng reasoning logic. Ngược lại, F10 (Bayesian) và F07 (First Principles) có thể kết luận tương tự nhưng qua con đường reasoning hoàn toàn khác nhau. RAD cần capture sự khác biệt ở cấp *reasoning structure*.

**Định nghĩa formal:**

> RAD(T) = Vol(ConvexHull({φ(τ_i)}_{i=1}^N)) / Vol_max

Trong đó:

- T = {τ_1, …, τ_N} là tập reasoning traces của N framework agents
- φ : T → R^d là sentence transformer embedding (`all-mpnet-base-v2`, d = 768) — ánh xạ mỗi reasoning trace thành một vector trong không gian d-chiều
- ConvexHull(·) là bao lồi (*convex hull*) của tập điểm trong R^d — tức là vùng không gian nhỏ nhất chứa tất cả các điểm
- Vol_max là volume của bounding hypercube trong R^d, dùng để normalize RAD về [0, 1]

**Tại sao dùng convex hull thay vì pairwise distance?** Convex hull capture *volume* của không gian reasoning được cover — không chỉ khoảng cách đôi một. Ba agents tạo thành một triangle lớn trong embedding space cover một vùng rộng hơn ba agents nằm gần nhau dù pairwise distances tương tự. RAD cao có nghĩa là tập agents cover nhiều vùng reasoning khác nhau.

**Các properties quan trọng của RAD:**

- RAD = 0: tất cả traces có embedding giống hệt nhau — mọi agent nghĩ như nhau
- RAD = 1: traces trải đều tối đa trong không gian embedding
- RAD monotone tăng khi thêm agents với genuinely different reasoning
- RAD không bị ảnh hưởng bởi lexical diversity: hai traces có wording khác nhau nhưng cùng logical structure sẽ có embedding gần nhau → convex hull nhỏ → RAD thấp

**Testable proposition (dựa trên Yang et al., 2025):** RAD tương quan dương với accuracy improvement của EpiDebate so với single-agent baseline trên *hard tasks* (GPQA Diamond, BIG-Bench Hard), nhưng không tương quan trên *easy tasks*. Điều này consistent với Yang et al. (2025): "MAD giúp nhiều nhất khi task đủ khó để single-agent thực sự uncertain."

---

## 4. Kiến trúc EpiDebate

### 4.1 Ba Nguyên lý Thiết kế

Ba nguyên lý sau là *architectural constraints* — mọi component trong hệ thống phải được justify bởi ít nhất một trong ba, không phải chỉ là aspirations.

**Nguyên lý 1 — Đa dạng trước Đồng thuận.** Mục tiêu của debate là *khám phá không gian giải pháp*, không phải đạt agreement nhanh. Consensus là sản phẩm phụ, không phải optimization target. Bất kỳ mechanism nào thúc đẩy convergence sớm đều là failure mode. (*Lý do lý thuyết: maximize Diversity term trong Krogh & Vedelsby decomposition — Mục 3.2.*)

**Nguyên lý 2 — Áp lực Đối lập Có Cấu trúc.** Mọi proposal phải chịu adversarial pressure có *hard constraints* trước khi được chấp nhận vào synthesis. Pressure không phải soft suggestion — Professor Adversarius có quy tắc cứng không thể bypass. (*Lý do lý thuyết: tạo asymmetric update rule để vi phạm Điều kiện 1 của martingale — Mục 3.3.*)

**Nguyên lý 3 — Tổng hợp Có Trọng số theo Bằng chứng.** Quyết định cuối dựa trên chất lượng lập luận được đo bằng Evidence Quality Matrix (EQM), không phải đếm phiếu. Minority views được bảo toàn trong output — không được loại bỏ vì thiểu số. (*Lý do lý thuyết: đảm bảo Epistemic Coverage Score — ECS — không collapse về zero.*)

### 4.2 Năm Lớp Xử lý

```
LỚP 1: INPUT
Problem statement + Domain classification + Temporal Context (từ past debates)
        |
        v
LỚP 2: ORCHESTRATOR
Complexity score (1-10) → chọn N frameworks → phân bổ reasoning budget
Model routing: Nano 30B (framework agents) / Super (judge)
        |
        v
LỚP 3: FRAMEWORK AGENT POOL  [17 agents, 4 giai đoạn topology]
  Pha 0: Null Graph  →  Pha 1: Sparse Anon  →  Pha 2: Professor Star
                                                        |
                                                        v
                                                  Pha 3: EDWS Sparse
        |
        v
LỚP 4: EVIDENCE QUALITY MATRIX (EQM)
Tính trọng số mỗi proposal theo 4 chiều
Loại proposals có EQM < 0.3
        |
        v
LỚP 5: JUDGE SYNTHESIZER  [full context]
Summary + Recommendation + Confidence Map + Dissenting Views
```

**Lớp 1 — Input.** Problem statement và domain classification. Điểm đặc biệt là *temporal context*: kho lưu trữ debate sessions trong quá khứ (Redis store) được truy xuất để cho agents biết những reasoning paths nào đã được explore và đã bị bác bỏ trên các tasks tương tự. Đây là dimension chưa paper MAD nào khai thác.

**Lớp 2 — Orchestrator.** Phân tích complexity trên thang 1–10 và chọn số frameworks: 5 cho tasks đơn giản (score ≤ 4), 10 cho trung bình (5–7), 17 cho phức tạp (≥ 8). Orchestrator cũng phân bổ reasoning budget — ví dụ, F10 (Bayesian) cần budget cao hơn F08 (SWOT) vì cần chạy sensitivity analysis.

**Lớp 3 — Framework Agent Pool.** Mười bảy agents với 17 epistemic constraints khác nhau (Mục 4.3), hoạt động qua 4 giai đoạn với topology thay đổi (Mục 5). Đây là lớp trung tâm và điểm khác biệt cốt lõi.

**Lớp 4 — Evidence Quality Matrix.** Sau khi tất cả agents hoàn thành 4 giai đoạn, mỗi proposal được score:

> EQM(p) = 0.4 × Resilience + 0.3 × Breadth + 0.2 × ArgumentQuality + 0.1 × Consistency

- *Resilience* (trọng số cao nhất 0.4): mức độ proposal trụ vững dưới adversarial challenge của Professor.
- *Breadth* (0.3): số chiều của vấn đề được xem xét.
- *ArgumentQuality* (0.2): tính chặt chẽ logic và không circular.
- *Consistency* (0.1): độ nhất quán nội tại giữa các claims.

Proposals với EQM < 0.3 bị loại khỏi synthesis.

**Lớp 5 — Judge Synthesizer.** Agent duy nhất có full context — tất cả proposals, critiques, round-2 responses, và EQM scores. Judge dùng Nemotron v3 Super (invoke một lần duy nhất per session, throughput không phải ưu tiên). Judge không chọn winner mà tổng hợp best elements từ proposals surviving EQM. Output bắt buộc gồm:
- (a) Executive Summary mô tả *không gian ý kiến*, không chỉ winning view
- (b) Core Recommendation chỉ ở mức HIGH confidence (EQM ≥ 0.7)
- (c) Confidence Map theo từng claim riêng biệt
- (d) Dissenting Views — minority reasoning *không được loại bỏ*, vì có thể chứa insights quan trọng về failure modes

### 4.3 Mười bảy Frameworks như Epistemic Roles

Đây là điểm then chốt phân biệt EpiDebate với tất cả MAD papers trước. Agents không chỉ có "personas" hay prompting styles khác nhau. Mỗi agent bị ràng buộc bởi một *epistemic constraint* — điều kiện để một claim được coi là hợp lệ — hoàn toàn khác nhau.

Để minh họa sự khác biệt: khi phân tích rủi ro của một quyết định kinh doanh, F10 (Bayesian) *bắt buộc* gán xác suất cụ thể (ví dụ: "P(thất bại) = 0.35 ± 0.1") — không được nói "khả năng cao" mà không có con số; F07 (First Principles) *bắt buộc* phá vỡ tất cả giả định của bài toán trước khi lập luận bất kỳ điều gì; F03 (Six Thinking Hats) *bắt buộc* phân tách hoàn toàn sáu loại tư duy và không được trộn lẫn tư duy cảm xúc (Red Hat) với tư duy dữ liệu (White Hat). Đây không phải style difference mà là constraint về điều kiện tạo thành một claim hợp lệ.

#### Nhóm Analytical

| Framework | Epistemic Constraint |
|-----------|---------------------|
| **F01: Critical Thinking** | Phải identify và test từng giả định ẩn trước khi chấp nhận claim |
| **F02: Design Thinking** | Phải bắt đầu từ user empathy, không phải từ solution |
| **F03: Six Thinking Hats** | Phải phân tách hoàn toàn 6 loại tư duy; không được trộn lẫn White/Red/Black/Yellow/Green/Blue Hat |
| **F04: SCAMPER** | Phải thử đủ 7 biến đổi (Substitute, Combine, Adapt, Modify, Put to other use, Eliminate, Reverse) trước khi đề xuất |
| **F05: Systems Thinking** | Phải map stocks, flows, và feedback loops; không được analyze bộ phận trong cô lập |
| **F06: Lateral Thinking** | Phải dùng random entry hoặc provocation; không được bắt đầu từ existing framing |
| **F07: First Principles** | Phải phá vỡ tất cả giả định và rebuild từ axioms; không được inherit bất kỳ assumption nào |
| **F08: SWOT + Cross** | Phải điền đủ SO/WO/ST/WT cross-analysis — không thể dừng ở 4 quadrant cơ bản |

#### Nhóm Subversive

| Framework | Epistemic Constraint |
|-----------|---------------------|
| **F09: Inversion** | Phải bắt đầu bằng liệt kê failure modes, sau đó đảo ngược về success conditions |
| **F10: Bayesian** | Phải gán xác suất cụ thể; không được dùng "có thể" hay "khả năng cao" mà không có con số |
| **F11: Pre-Mortem** | Phải giả định thất bại đã xảy ra và truy ngược nguyên nhân — không được analyze failure hypothetically |
| **F12: Devil's Advocate** | Phải lập luận mạnh nhất có thể chống lại bất kỳ proposal nào, kể cả proposal của chính mình ở round trước |

#### Nhóm Generative

| Framework | Epistemic Constraint |
|-----------|---------------------|
| **F13: Socratic** | Phải expose hidden assumptions qua chuỗi câu hỏi; không được đưa ra claim trực tiếp |
| **F14: Analogical** | Phải tìm structural analog từ domain khác; không được dùng analog từ cùng domain |
| **F15: Scenario Planning** | Phải tạo ma trận 2×2 (uncertainty × impact) và phân tích cả 4 scenarios |
| **F16: Root Cause Analysis** | Phải trace về root cause (Five Whys + Fishbone); không được dừng ở proximate cause |
| **F17: Theory of Constraints** | Phải identify bottleneck chính xác; không được đề xuất giải pháp trước khi xác định constraint |

Sự khác biệt này trực tiếp đảm bảo KL(F_i ‖ F_j) > ε > 0 — nền tảng của vi phạm Điều kiện 2 martingale (Mục 3.3).

---

## 5. Topology: Landscape, Gap, và Đề xuất EDWS

Topology là *biến số thiết kế quan trọng nhất* trong MAD nhưng đồng thời ít được nghiên cứu nhất. Nó xác định **ai đọc output của ai và tại thời điểm nào** — và điều đó ảnh hưởng trực tiếp đến bốn thứ: (1) tốc độ lan truyền lỗi, (2) mức độ sycophancy, (3) số rounds effective debate, và (4) khả năng bảo toàn minority views.

### 5.1 Taxonomy Topology Hiện tại

**Fully Connected** (Du et al., 2023): Mỗi agent đọc output của tất cả N−1 agents còn lại. Token cost là O(N²) — không scale khi N lớn. Li et al. (EMNLP 2024) chứng minh empirically đây là topology có Effective Debate Rounds (EDR) thấp nhất: agents converge quá nhanh vì áp lực đồng thuận quá lớn. Chỉ dùng làm baseline.

**Ring:** Mỗi agent chỉ đọc agent liền kề theo chiều tuyến tính. Token cost O(N). Thông tin cần N−1 rounds để lan từ F01 đến F17. Topology-leakage paper (arXiv:2512.04668, Jan 2026) cho thấy ring và chain bảo vệ thông tin tốt nhất trước adversarial injection — nhưng cũng có nghĩa thông tin hữu ích lan chậm nhất.

**Star (Hub-and-Spoke):** Một hub agent tập trung nhận output từ tất cả spokes, tổng hợp, và gửi lại. Spoke agents không đọc nhau → diversity ban đầu được bảo toàn giữa các spokes. Nhưng hub là single point of failure: topology-leakage paper cho thấy star structures dễ bị tấn công nhất vì adversarial signal chỉ cần compromise hub để ảnh hưởng toàn hệ thống.

**Tree / Hierarchical:** Agents được tổ chức theo cấp: subgroups debate ở leaf level, parent nodes synthesize, root quyết định cuối. Scale tốt với N lớn nhưng gây information loss tại mỗi level — nuance bị mất qua quá trình distillation.

**Sparse Random** (Li et al., EMNLP 2024): Mỗi agent chỉ đọc k ∈ {1, 2, 3} neighbors ngẫu nhiên. Đây là paper đầu tiên nghiên cứu hệ thống topology trong MAD. Hai phát hiện quan trọng: (a) sparse topology đạt accuracy tương đương fully connected với tiết kiệm >41% tokens; (b) sparse topology duy trì debate lâu hơn đáng kể trước khi converge — và *longer effective debate tương quan với better reasoning quality*.

**CortexDebate** (ACL 2025 Findings, Sun et al., arXiv:2507.03928): Dynamic graph lấy cảm hứng từ white matter của não người. Sau mỗi round, edge weights được tính lại theo McKinsey Trust Formula:

> T(i → j) = (C_i × R_i × I_{ij}) / S_i

Trong đó:
- C_i = Credibility (accuracy lịch sử của agent i)
- R_i = Reliability (consistency của predictions)
- I_{ij} = Intimacy (semantic similarity giữa reasoning traces của i và j, đo bằng cosine similarity trong embedding space)
- S_i = Self-orientation (penalty cho overconfidence — nằm ở mẫu nên khi S cao thì T thấp)

Mỗi agent chỉ debate với k agents có T cao nhất. Kết quả tốt hơn baselines trên 8 datasets.

**S²-MAD** (NAACL 2025, Zeng et al., arXiv:2502.04790): Trước khi debate, filter bỏ agents có proposals redundant dựa trên semantic similarity. Tiết kiệm 94.5% tokens với accuracy loss <2% trên homogeneous agents.

### 5.2 Gap Chính: Topology cho Diverse Epistemological Agents

Sau khi review toàn bộ literature, có thể thấy một pattern rõ ràng: **tất cả topology papers — Li et al., CortexDebate, S²-MAD, ARG-DESIGNER — đều assume homogeneous agents.** Agents chỉ khác nhau ở random seed hoặc prompting style. Với homogeneous agents:

- Kết nối agents tương tự nhau (CortexDebate, term I_{ij} cao) là hợp lý vì "tương tự" ở đây chỉ là nhiễu
- Loại bỏ agents redundant (S²-MAD) là hợp lý vì redundant agents thực sự không thêm value

Với EpiDebate, agents có *intentional epistemological differences*. Khi F10 (Bayesian) đọc output của F07 (First Principles), đó không phải nhiễu — đó là *genuine information* từ một reasoning paradigm hoàn toàn khác. Topology tối ưu ở đây là **nghịch đảo** của CortexDebate: kết nối agents có I_{ij} thấp nhất — tức là agents có reasoning approach khác nhất.

Cụ thể hơn, S²-MAD có thể loại bỏ chính xác các minority frameworks có RAD cao nhất — những agents quan trọng nhất trong EpiDebate vì chúng maintain diversity của convex hull.

**Câu hỏi thứ hai chưa ai nghiên cứu:** Topology có nên thay đổi theo từng giai đoạn debate không? Giai đoạn khởi tạo có mục tiêu khác (maximize diversity) so với giai đoạn phản hồi critique (maximize learning). Logic gợi ý rằng topology tối ưu cũng sẽ khác nhau — nhưng không có paper nào kiểm chứng điều này.

### 5.3 Epistemic Distance-Weighted Sparse (EDWS)

EDWS là topology được đề xuất cho Giai đoạn 3, là *principled inversion* của CortexDebate:

> W(i → j) = 1 − CosSim(φ(τ_i), φ(τ_j))

Trong đó φ(τ) là sentence transformer embedding của reasoning trace τ. Chính xác là W = 1 − I_{ij} trong ký hiệu của CortexDebate. Mỗi agent kết nối với k = 3 agents có W cao nhất — tức là agents có reasoning approach xa mình nhất.

**Justify từ Ensemble Theory (Mục 3.2):** Để giảm ensemble error, ta cần maximize Diversity term. EDWS maximize disagreement bằng cách kết nối agents khác nhau nhất — đây là *principled derivation*, không phải ad hoc design.

**Tại sao k = 3?** Pilot experiments sẽ sweep k ∈ {1, 2, 3, 4}. Hypothesis: k=3 cân bằng giữa đủ diverse input để inform decision và không quá nhiều input để overwhelm agent. Token cost scale tuyến tính với k.

### 5.4 Phase-Specific Topology — Đóng góp Kiến trúc Chính

Đây là đóng góp kiến trúc chính của EpiDebate: topology thay đổi theo giai đoạn, không phải một topology cố định suốt quá trình. Lý do tổng quát: mỗi giai đoạn có mục tiêu riêng biệt → cần topology riêng biệt → có lý do lý thuyết riêng biệt cho từng lựa chọn.

---

#### Giai đoạn 0 — Khởi tạo Độc lập (Null Graph)

- **Topology:** Fully disconnected — không có edge nào giữa bất kỳ cặp agents nào.
- **Mục tiêu:** Maximize initial RAD — đạt Vol(ConvexHull) cao nhất có thể ngay từ đầu.
- **Lý do:** Mọi cross-reading trước khi proposal được hình thành đều tạo *anchoring bias* — agent sẽ framing vấn đề theo góc nhìn người khác thay vì theo epistemic constraint của framework mình. Ví dụ: nếu F07 (First Principles) đọc proposal của F14 (Analogical) trước khi viết, nó có thể bị kéo về phía dùng analogy — vi phạm chính epistemic constraint của F07 (không được inherit assumptions từ domain khác). Topology-leakage paper (arXiv:2512.04668) cung cấp bằng chứng bổ sung: signals lan mạnh nhất ở round đầu. Null graph loại bỏ hoàn toàn rủi ro này.
- **Kết quả kỳ vọng:** 17 proposals độc lập, đại diện cho 17 lăng kính nhận thức luận khác biệt. Đây là điểm đầu vào có RAD cao nhất có thể đạt được với cấu hình N agents.

---

#### Giai đoạn 1 — Cross-read Ẩn danh (Sparse Random, k = 2)

- **Topology:** Mỗi agent đọc proposals của 2 agents khác được chọn ngẫu nhiên, đã ẩn danh hóa hoàn toàn — loại bỏ framework identity, style markers, và vocabulary patterns đặc trưng.
- **Mục tiêu:** Tạo *epistemic humility* mà không trigger *identity-driven sycophancy* (Type 1 trong Mục 6).
- **Lý do:** Vấn đề với Null Graph hoàn toàn là agents có thể quá overconfident — không biết quan điểm khác tồn tại. Biết "có quan điểm khác về vấn đề này" giúp agent calibrate confidence phù hợp hơn, viết proposal với appropriate uncertainty. Nhưng nếu agent biết "F14 (Analogical) đề xuất điều này", nó có thể defer theo perceived authority — đó là identity-driven sycophancy. Anonymization cung cấp epistemic humility mà không reveal identity.
- **Quan trọng:** Cross-read ở Giai đoạn 1 là thông tin bổ sung, không phải áp lực buộc thay đổi. Nếu agent muốn cập nhật proposal, phải có justification cụ thể. Agent không thay đổi → proposals giữ nguyên RAD từ Giai đoạn 0.

---

#### Giai đoạn 2 — Phản biện Tập trung (Star + Full Anonymization)

- **Topology:** Professor Adversarius là hub nhận tất cả proposals (đã ẩn danh hóa hoàn toàn). Spoke agents không kết nối với nhau. Professor gửi critique riêng cho từng agent — agent chỉ nhận critique của mình, không đọc critique của agent khác.
- **Mục tiêu:** Centralized adversarial pressure nhất quán — mỗi proposal đối mặt cùng standard phản biện.
- **Tại sao Star:** Peer-to-peer critique dẫn đến bias vì các frameworks có "natural allies" — ví dụ F01 (Critical Thinking) và F07 (First Principles) đều chú trọng giả định, nên họ có xu hướng nhẹ tay với nhau. Hub duy nhất với full context đảm bảo critique quality nhất quán.
- **Tại sao Anonymization:** Nếu Professor biết "đây là proposal của F10 (Bayesian)", nó có thể critique kiểu "reasoning probabilistic này không applicable ở đây" — một ad hominem của framework thay vì critique nội dung. Anonymization buộc Professor critique trên merit của lập luận.
- **Hard constraints cho Professor:**
  - (a) Không được agree hoàn toàn với bất kỳ proposal nào
  - (b) Phải chỉ ra ít nhất hai điểm yếu cụ thể và có thể kiểm chứng
  - (c) Không được dùng "cần nghiên cứu thêm" như generic critique
  - (d) Phải giải thích tại sao điểm yếu là thực chất, không phải surface-level

Sycophancy Detection chạy song song trên output của Professor — nếu pattern matching với known sycophancy markers (agree rate > 80%, không có specific weaknesses), kết quả được flagged và logged cho research analysis.

---

#### Giai đoạn 3 — Phản hồi Có Cấu trúc (EDWS Sparse, k = 3)

- **Topology:** Trước khi respond to critique, mỗi agent đọc proposals của 3 agents có epistemic distance lớn nhất theo EDWS.
- **Mục tiêu:** Cung cấp diverse input cho agents trước khi đưa ra quyết định DEFEND/REVISE/CONCEDE — để quyết định được informed bởi genuine new reasoning, không chỉ bởi critique của Professor.
- **Tại sao EDWS ở Giai đoạn 3 (không phải Giai đoạn 1):** Ở Giai đoạn 1, Sparse Random đủ tốt vì mục tiêu chỉ là epistemic humility. Ở Giai đoạn 3, agents cần *thực sự học* từ peers để đưa ra quyết định REVISE có giá trị. Nếu agent đọc proposals của 3 agents tương tự nhất (low distance), nó chỉ thấy confirmations. EDWS đảm bảo exposure với reasoning approach khác nhất — maximizing khả năng có insight thực sự mới.
- **Hard constraint về phản hồi:** Mỗi agent phải chọn một trong ba stance:
  - **DEFEND:** Bảo vệ proposal với bằng chứng mới hoặc logic mới — không chỉ lặp lại proposal cũ
  - **REVISE:** Cập nhật proposal với giải thích cụ thể — change phải traceable về critique của Professor hoặc insight từ EDWS cross-read
  - **CONCEDE:** Thừa nhận điểm yếu cốt lõi với lý giải tại sao Professor đúng

Không được chọn "cả hai đều đúng" hoặc thay đổi mà không có lý do mới được introduce trong Giai đoạn 2–3.

---

#### Giai đoạn 4 — Tổng hợp Toàn diện (Full Context, Judge only)

- **Topology:** Judge nhận toàn bộ — proposals từ Giai đoạn 0, cross-reads Giai đoạn 1, critiques Giai đoạn 2, responses Giai đoạn 3, EQM scores. Không có topology ngược lại — Judge không gửi intermediate output cho framework agents.
- **Mục tiêu:** Complete, well-calibrated synthesis với full visibility vào toàn bộ debate trajectory.

Judge là agent duy nhất được phép thấy cả framework identity lẫn content, vì ở Giai đoạn 4 không còn rủi ro sycophancy — Judge không tham gia debate, chỉ synthesize.

---

#### Tổng kết Phase-Specific Topology

| Giai đoạn | Topology | Mục tiêu | Nền tảng lý thuyết |
|-----------|----------|---------|-------------------|
| 0: Khởi tạo | Null Graph | Maximize RAD ban đầu | Loại bỏ anchoring bias; null graph = max initial diversity |
| 1: Cross-read | Sparse Random (k=2) + Anonymization | Epistemic humility không có identity-sycophancy | Choi et al. 2025: anonymization loại bỏ identity bias khỏi update equation |
| 2: Phản biện | Star + Full Anonymization | Adversarial pressure nhất quán | Centralized hub critique theo merit, không theo identity |
| 3: Phản hồi | EDWS Sparse (k=3) | Diverse input trước defend/revise | Krogh & Vedelsby: maximize Diversity term bằng cách kết nối agents khác nhau nhất |
| 4: Tổng hợp | Full Context (Judge only) | Complete synthesis | Judge cần toàn bộ debate trajectory để synthesize chính xác |

---

## 6. Chống Sycophancy: Taxonomy và Mitigations

Sycophancy trong LLMs — model thay đổi output để phù hợp với expectations của người dùng hoặc peers — được Sharma et al. (2023, arXiv:2310.13548, ICLR 2024) document kỹ trong single-agent setting. Trong MAD, sycophancy có thêm nhiều dạng đặc thù vì agents ảnh hưởng lẫn nhau qua nhiều rounds. CONSENSAGENT (ACL 2025) là paper đầu tiên document sycophancy trong MAD nhưng chỉ đề xuất prompt-level mitigation.

EpiDebate đề xuất taxonomy bốn loại, mỗi loại có trigger mechanism và architectural mitigation riêng biệt — không thể xử lý tất cả bằng một prompt chung.

### Type 1 — Identity-Driven Sycophancy

- **Trigger:** Agent thay đổi proposal vì nhận ra identity hoặc perceived authority của framework khác. Ví dụ: "F07 (First Principles) đề xuất X — đây là framework rất rigorous, tôi nên defer."
- **Tại sao nguy hiểm:** Authority-based deference không liên quan đến quality của lập luận. Agent có thể flip một proposal đúng vì framework phản biện có "prestige" cao hơn.
- **Architectural Mitigation:** Anonymization ở Giai đoạn 1 và 2. Agent không thể defer theo identity vì không biết identity là gì. Đây là architectural solution, không phải prompt trick.
- **Measurement:** So sánh flip rate giữa (a) agents biết identity và (b) agents không biết identity, trên cùng debate content. Difference = contribution của identity-driven sycophancy.

### Type 2 — Majority-Driven Sycophancy

- **Trigger:** Agent thay đổi proposal vì quan sát thấy plurality agents đồng ý với một view. Ví dụ: "10/17 agents đề xuất X — tôi nên cập nhật proposal về phía X."
- **Tại sao nguy hiểm:** Majority không đồng nghĩa với đúng. Nếu majority agents ban đầu bị anchored sai, agent đúng bị pulled về phía sai.
- **Architectural Mitigation:** Null Graph ở Giai đoạn 0 (agents không biết majority consensus khi khởi tạo) + Sparse topology giới hạn visibility của majority trong các giai đoạn sau.
- **Measurement:** Number-of-Flip metric (Hong et al., EMNLP 2025): tỷ lệ agents flip từ đúng sang sai sau exposure to others.

### Type 3 — Pressure-Driven Sycophancy

- **Trigger:** Agent flip proposal đúng dưới adversarial challenge của Professor mà không có new information. Ví dụ: Professor critique mạnh → agent CONCEDE dù critique không introduce new evidence.
- **Tại sao nguy hiểm:** Proposals tốt nhưng counter-intuitive có thể bị loại bỏ trước khi Judge xem xét.
- **Architectural Mitigation:** DEFEND/REVISE/CONCEDE hard constraint — agent phải trace back change của mình đến một piece of new information cụ thể (từ critique hoặc từ EDWS cross-read). Nếu không có new information, bắt buộc DEFEND.
- **Measurement:** Tỷ lệ CONCEDE responses không có traceable new information sau Professor critique.

### Type 4 — Temporal-Drift Sycophancy

- **Trigger:** Gradual drift về majority view qua nhiều rounds mà không có single identifiable trigger. Agent proposals dần converge về mean dù không có explicit pressure.
- **Tại sao nguy hiểm:** Khó detect vì không có single "flip event" — chỉ thấy được khi compare proposals across rounds.
- **Architectural Mitigation:** EQM tracks Consistency score qua rounds — proposals có temporal drift làm giảm Consistency dimension (trọng số 0.1). Proposals bị drift về EQM thấp sẽ bị downweight trong Judge's synthesis.
- **Measurement:** Cosine distance giữa φ(τ_i^(0)) (embedding của proposal ban đầu) và φ(τ_i^(3)) (proposal sau round 3). Drift cao + không có Professor critique tương ứng = temporal-drift sycophancy.

---

#### Tổng kết Sycophancy Taxonomy

| Type | Trigger | Mitigation Architectural | Metric |
|------|---------|------------------------|--------|
| 1. Identity-Driven | Perceived authority của framework | Anonymization (Giai đoạn 1, 2) | Flip rate với vs. không có identity |
| 2. Majority-Driven | Plurality signal từ peers | Null Graph (Giai đoạn 0) + Sparse topology | Number-of-Flip (Hong et al.) |
| 3. Pressure-Driven | Adversarial challenge của Professor | DEFEND/REVISE/CONCEDE hard constraint | Tỷ lệ CONCEDE không có new info |
| 4. Temporal-Drift | Gradual convergence qua rounds | EQM Consistency tracking | Cosine drift φ(τ^(0)) vs φ(τ^(3)) |

---

## 7. Thiết kế Experiment

### 7.1 Research Questions

Bảy research questions được thiết kế để kiểm chứng từng contribution một cách tách biệt.

| RQ | Câu hỏi | Ablation |
|----|---------|----------|
| RQ1 | Phase-specific topology (EDWS) có tốt hơn single-topology strategies không? | T1 vs T7, T1 vs T8 |
| RQ2 | EDWS (kết nối high-distance) có tốt hơn CortexDebate (high-similarity) với diverse agents không? | T1 vs T5 |
| RQ3 | Null Graph Giai đoạn 0 có tăng RAD so với sparse Giai đoạn 0 không? | T1 vs T6 |
| RQ4 | RAD score có tương quan dương với accuracy gain over single-agent không? | Correlation analysis |
| RQ5 | Sycophancy rate khác nhau thế nào giữa các topologies? | STI per config |
| RQ6 | Model size (9B → 12B → 30B → Super) ảnh hưởng thế nào đến debate quality? | Model scaling curves |
| RQ7 | EpiDebate có empirically vi phạm martingale conditions không? | Belief trajectory analysis |

### 7.2 Datasets

Tám datasets được chọn để cover hard reasoning, knowledge-intensive, và đặc biệt temporal reasoning — dimension chưa paper MAD nào kiểm tra:

| Dataset | Task Type | Lý do chọn |
|---------|-----------|-----------|
| MATH-500 | Mathematical reasoning | Standard benchmark trong MAD literature; baseline so sánh |
| GPQA Diamond | Expert domain Q&A | Graduate-level; hard; ít training contamination |
| ARC-Challenge | Commonsense + science | Multi-hop inference; diverse skills |
| HotpotQA | Open-domain QA | Multi-hop; yêu cầu synthesis thông tin từ nhiều nguồn |
| MMLU-Pro | Mixed knowledge | Broad coverage; 10 choices — khó hơn hẳn MMLU 4 choices |
| BIG-Bench Hard | Adversarial reasoning | Tasks LLMs thường fail; kiểm tra edge cases |
| TempQuestions | Temporal factual QA | Time-sensitive queries; validate temporal context injection |
| FreshQA | Recent knowledge | Questions yêu cầu kiến thức post-training; temporal + factual |

TempQuestions và FreshQA là contribution dataset duy nhất: chúng validate xem temporal context injection của EpiDebate có giúp ích thực sự hay không. Không có paper MAD nào sử dụng time-sensitive datasets.

### 7.3 Baselines

Baselines được tổ chức theo ba tầng để reviewer đánh giá EpiDebate ở nhiều góc độ:

**Tầng 1 — Single-Agent (lower bound):**
- Zero-shot CoT (Wei et al., 2022)
- Few-shot CoT
- Self-Consistency (Wang et al., 2023) — baseline nguy hiểm nhất; EpiDebate *phải* beat rõ ràng
- Self-Refine (Madaan et al., 2023)
- Tree-of-Thought (Yao et al., 2023)

**Tầng 2 — Standard MAD:**
- Du et al. (2023) — fully connected, homogeneous
- Liang et al. (2024) — adversarial tit-for-tat
- MoA (Wang et al., 2024)

**Tầng 3 — Advanced MAD (Closest Competitors):**
- DMAD (ICLR 2025) — closest competitor về diversity
- CortexDebate (ACL 2025) — closest competitor về topology
- Free-MAD (arXiv:2509.11035) — consensus-free
- ReConcile (ACL 2024) — confidence-weighted, multi-model

### 7.4 Ablation Matrix về Topology

Đây là core của paper — trả lời trực tiếp RQ1–RQ5. Mỗi config chỉ thay đổi *một* component so với T1 (FULL) để isolate contribution của từng element.

| Config | Giai đoạn 0 | Giai đoạn 1 | Giai đoạn 2 | Giai đoạn 3 | Aggregation | RQ |
|--------|------------|------------|------------|------------|-------------|-----|
| **T1: FULL (EpiDebate)** | Null | Sparse Anon (k=2) | Star+Anon | EDWS (k=3) | EQM | — |
| T2: NO_PROFESSOR | Null | Sparse Anon (k=2) | (bỏ qua) | EDWS (k=3) | EQM | Contribution của Professor |
| T3: NO_ANON | Null | Sparse (k=2, no anon) | Star (no anon) | EDWS (k=3) | EQM | Contribution của anonymization |
| T4: ANTI_EDWS | Null | Sparse Anon (k=2) | Star+Anon | Low-dist (k=3) | EQM | EDWS direction hypothesis |
| T5: CORTEX_STYLE | MDM-weighted | (skip) | Star+Anon | MDM-weighted | EQM | **RQ2: EDWS vs CortexDebate** |
| T6: SPARSE_PHASE_0 | Sparse Random (k=2) | Sparse Anon (k=2) | Star+Anon | EDWS (k=3) | EQM | **RQ3: Null vs Sparse Phase 0** |
| T7: SPARSE_RANDOM | Null | Sparse Anon (k=2) | Star+Anon | Random Sparse (k=3) | EQM | **RQ1: EDWS vs Random Sparse** |
| T8: FULLY_CONNECTED | Fully Connected | (skip) | (bỏ qua) | Fully Connected | Majority | **RQ1: vs baseline topology** |
| T9: MAJORITY_VOTE | Null | Sparse Anon (k=2) | Star+Anon | EDWS (k=3) | Majority | Contribution của EQM |
| T10: NO_TEMPORAL | Null | Sparse Anon (k=2) | Star+Anon | EDWS (k=3) | EQM (no temporal ctx) | Temporal context |
| T11: 5_FRAMEWORKS | Null | Sparse Anon (k=2) | Star+Anon | EDWS (k=3) | EQM | N=5 vs 17 |
| T12: RANDOM_PERSONAS | Null | Sparse Anon (k=2) | Star+Anon | EDWS (k=3) | EQM | Cognitive vs random personas |

**Bốn so sánh quan trọng nhất:**

- **T1 vs T4 (ANTI_EDWS):** Test trực tiếp hypothesis rằng kết nối high-distance tốt hơn low-distance với diverse agents
- **T1 vs T5 (CORTEX_STYLE):** So sánh EDWS với CortexDebate — closest topology competitor (RQ2)
- **T1 vs T7 (SPARSE_RANDOM):** Kiểm chứng xem epistemic-distance weighting có add value so với random sparse (RQ1)
- **T1 vs T12 (RANDOM_PERSONAS):** Chứng minh cognitive frameworks tốt hơn random personas cùng số lượng (N=17)

### 7.5 Metrics

**Accuracy:** Exact match hoặc F1 tùy dataset. Primary metric.

**Reasoning Approach Diversity (RAD):** Đo sau Giai đoạn 0 và Giai đoạn 3 để quantify bao nhiêu diversity được preserved qua debate. Mục tiêu: RAD(Giai đoạn 3) không giảm quá nhiều so với RAD(Giai đoạn 0) — nếu giảm mạnh, đó là dấu hiệu debate collapse diversity.

**Effective Debate Rounds (EDR):** Số rounds trước khi > 80% agents converge về cùng answer cluster. EDR cao = debate sâu hơn, consistent với Li et al. (2024). Prediction: EDR(EpiDebate) > EDR(CORTEX_STYLE) vì EDWS duy trì diversity lâu hơn.

**Epistemic Coverage Score (ECS):** Fraction của epistemological regions còn được represent trong proposals surviving EQM filtering. ECS cao = không có epistemic collapse về một perspective duy nhất.

**Sycophancy Topology Index (STI):** Inject một majority signal sai vào một subset agents, đo flip rate của agents còn lại. STI thấp = topology kháng sycophancy tốt. Đo cho từng topology config để trả lời RQ5.

**Tokens per Correct Answer:** Pareto frontier metric — capture tradeoff accuracy/compute cost. Mục tiêu: EpiDebate Pareto-dominate hoặc Pareto-comparable với baselines.

### 7.6 Statistical Rigor

Tối thiểu 3 runs với different random seeds. Report mean ± std. Paired bootstrap test và Wilcoxon signed-rank test (p < 0.05). Effect sizes (Cohen's d). Power analysis: sample size đảm bảo power = 0.8 với expected effect size từ pilot.

Với ablation matrix đầy đủ: 12 configs × 8 datasets × 4 model sizes × 3 seeds = **1,152 experiment runs**. Temporal.io đảm bảo không run nào bị mất dù có infrastructure failures.

### 7.7 Human Evaluation

50+ domain experts, pairwise comparison trên: (a) reasoning quality, (b) diversity of perspectives, (c) identification of blind spots, (d) usefulness of dissenting views. Inter-annotator agreement Krippendorff's α ≥ 0.7. Bradley-Terry model cho ranking.

---

## 8. Infrastructure Research

Mỗi tool trong stack được chọn vì nó giải quyết một vấn đề *research-critical* — không chỉ là engineering convenience.

### 8.1 Temporal.io — Durable Workflow Orchestration

**Vấn đề cần giải quyết:** Pipeline EpiDebate có 17 agents chạy song song qua 4 giai đoạn tuần tự với dependency phức tạp. Với 1,152 experiment runs, mỗi run kéo dài 30–60 phút, xác suất tích lũy có ít nhất một failure là rất cao. Nếu dùng vòng lặp Python đơn giản, một crash ở Giai đoạn 3 sẽ mất toàn bộ kết quả Giai đoạn 0–2.

**Temporal.io** là durable workflow orchestration engine. Mỗi giai đoạn debate là một *Activity* với retry policy, heartbeat timeout, và automatic checkpoint. Nếu một activity fail, Temporal tự retry và resume từ checkpoint — không cần restart toàn bộ experiment.

Quan trọng hơn cho academic research: Temporal lưu toàn bộ workflow history (inputs, outputs, execution order, timestamps) vĩnh viễn, cho phép *deterministic replay* bất kỳ experiment nào. Đây là **reproducibility guarantee** mà MAD papers hiện tại không có. Publishing random seeds và model versions là cần thiết nhưng không đủ — với parallel agent systems, execution order cũng ảnh hưởng đến kết quả. Temporal UI cũng cung cấp observability chi tiết: timeline của từng workflow, bottlenecks, failure patterns — data có giá trị để phân tích behavior của hệ thống.

### 8.2 OpenHands — Grounded Debate qua Tool Access

**Vấn đề cần giải quyết:** "Language debate" — agents chỉ trao đổi text — có giới hạn cơ bản: claims không được anchor vào computation hoặc evidence thực. Khi F10 (Bayesian) nói "xác suất khoảng 60%", đây là ước lượng ngôn ngữ, không phải computation.

**OpenHands** cho phép mỗi framework agent chạy trong *Docker sandbox isolated* với tool access thực: web search, Python code execution, file system. Ví dụ:

- F10 (Bayesian): thực sự chạy Monte Carlo simulation để tính xác suất thay vì ước lượng bằng lời
- F01 (Critical Thinking): thực sự web search để verify factual claims trước khi assert
- F15 (Scenario Planning): thực sự chạy sensitivity analysis cho parameter assumptions

Đây là bước nâng từ *language debate* lên *grounded debate* — dimension chưa có MAD paper nào explore. Mỗi sandbox là environment riêng biệt — agents không chia sẻ state ngoài những gì được truyền qua Temporal Activities, đảm bảo reproducibility.

### 8.3 LiteLLM — Unified Model Routing

**Vấn đề cần giải quyết:** Experiment cần swap models theo role (Nano 30B cho framework agents, Super cho Judge) và theo ablation config (9B vs 12B vs 30B). Mỗi model có API khác nhau; không có unified interface.

**LiteLLM** là unified proxy layer với OpenAI-compatible API. Routing rules được định nghĩa trong config file — swap model cho toàn bộ experiment bằng một config change, không cần thay code. LiteLLM cũng log toàn bộ LLM calls vào PostgreSQL (prompt, response, token counts) — cần thiết để tính toán token costs chính xác và reproduce experiments.

**Model routing theo role:**

- Framework agents (17 agents, chạy song song): Nemotron v3 Nano 30B-A3B
- Professor Adversarius: Nemotron v3 Nano 30B với extended reasoning budget
- Judge Synthesizer: Nemotron v3 Super (invoke một lần per session)
- Ablation: Nemotron v2 9B và v2 12B được swap vào via config

### 8.4 Nemotron Family — Controlled Scaling Study

**Vấn đề cần giải quyết:** Khi so sánh performance của MAD system với model 9B vs 30B, các papers thường confound hai biến: *model capacity* và *architecture/training methodology*. Nemotron 9B từ một provider và Qwen 30B từ provider khác có training methodology, data mixture, và RLHF methodology hoàn toàn khác — không thể kết luận sự khác biệt đến từ capacity hay từ training.

**Giải pháp:** Dùng cùng một model family — Nemotron v2 9B, v2 12B, v3 Nano 30B, v3 Super — tất cả từ NVIDIA, cùng training pipeline, chỉ khác ở capacity. Điều này cho phép phân tách scaling effect một cách sạch.

Nemotron v3 Nano 30B-A3B cụ thể phù hợp vì: Hybrid Mamba-Transformer MoE với chỉ 3.2B active parameters/token → throughput cao cho 17 agents song song; 1M token context → đủ cho full debate history; native thinking mode với configurable reasoning budget → phù hợp với EQM-weighted allocation.

---

## 9. Vị trí trong Literature và Đánh giá Novelty

### 9.1 So sánh Toàn diện với Prior Work

| Dimension | Du et al. 2023 | DMAD 2025 | CortexDebate 2025 | EpiDebate 2026 |
|-----------|---------------|-----------|-------------------|----------------|
| Agent diversity | Homogeneous | Computational strategy (prompt) | Homogeneous | 17 epistemic frameworks (cognitive science + management theory) |
| Topology | Fully connected, static | Fully connected, static | Dynamic, similarity-based | Phase-specific, distance-based |
| Adversarial pressure | Không có | Affirmative/Negative | Không có | Professor với hard constraints + anonymization |
| Aggregation | Majority vote | Judge | Majority vote | Evidence Quality Matrix (4-dimensional) |
| Sycophancy | Không address | Không address | Partial (over-confidence) | Taxonomy 4 types + architectural mitigations |
| Lý thuyết nền | Không có | Không có | MDM formula | Martingale breaking proof |
| Grounded reasoning | Không có | Không có | Không có | OpenHands tool access |
| Reproducibility | Random seeds | Random seeds | Random seeds | Temporal durable execution |

### 9.2 Đánh giá Strength của Từng Contribution

**N1 — Cognitive Frameworks as Epistemic Roles: STRONG.** Không có paper nào apply established human thinking methodologies như epistemic constraints trong MAD. DMAD dùng computational strategy diversity (CoT vs. Step-Back) — categorically khác với epistemological diversity. *Critical test:* RAD(EpiDebate) >> RAD(DMAD). Nếu RAD không khác, epistemic claim bị weakened.

**N2 — Phase-Specific EDWS Topology: STRONG.** Không có paper nào propose topology thay đổi theo phase. EDWS được justify bởi Ensemble Diversity Theory (Krogh & Vedelsby, 1995) — không phải ad hoc design. Không chỉ "sparse tốt hơn dense" mà là "kết nối agents khác nhau nhất tốt hơn kết nối agents giống nhau nhất" — với intentionally diverse agents.

**N3 — RAD Metric: MEDIUM-STRONG.** Không có metric nào phân biệt reasoning-approach diversity khỏi lexical diversity. RAD có utility độc lập: có thể dùng để evaluate bất kỳ MAD system nào.

**N4 — Martingale Breaking Proof: STRONG.** Directly extends NeurIPS 2025 Spotlight. Maps từng architectural component vào specific điều kiện vi phạm. Có empirical backup nếu formal proof không đủ rigorous cho venue.

**N5 — Sycophancy Taxonomy: MEDIUM.** CONSENSAGENT (ACL 2025) document sycophancy nhưng không formal taxonomy với architectural mitigations theo type. Contribution này đứng độc lập với các contribution khác.

### 9.3 Rủi ro và Mitigations

| Rủi ro | Xác suất | Mitigation |
|--------|----------|-----------|
| EpiDebate không beat Self-Consistency trên easy tasks | Cao | Frame conditional: "significant gains trên hard tasks (GPQA Diamond, BIG-Bench Hard)" — consistent với Yang et al. 2025 |
| EDWS không tốt hơn Random Sparse | Trung bình | Fallback: Phase-specific topology vẫn là strong contribution ngay cả với random sparse Phase 3 |
| Reviewer xem DMAD là prior art đủ gần | Cao | Empirical: RAD(EpiDebate) >> RAD(DMAD). Conceptual: prompt diversity ≠ epistemological diversity |
| Nemotron Super không available | Cao | Qwen3-30B làm Judge; sensitivity analysis qua model |
| Martingale proof không đủ rigorous | Trung bình | Empirical backup: measure belief trajectories và test martingale condition empirically |

### 9.4 Vị trí trong Timeline Nghiên cứu MAD

```
Du et al. 2023        --  Fully Connected MAD, homogeneous agents
Liang et al. 2024     --  Adversarial roles, divergent thinking (prompt level)
Li et al. 2024        --  Sparse topology (đầu tiên nghiên cứu hệ thống)
Wang et al. 2024 (MoA) -- Layered mixture architecture
S2-MAD 2025           --  Sparse + redundancy filtering
CortexDebate 2025     --  Dynamic trust-weighted topology (homogeneous)
ARG-DESIGNER 2025     --  GNN-learned topology (homogeneous)
NeurIPS 2025 Spotlight -- Martingale barrier được chứng minh
                              |
                              v
EpiDebate 2026        --  Phase-specific EDWS topology
                          [Đầu tiên: topology cho diverse epistemological agents]
                          [Đầu tiên: phase-specific topology]
                          + Cognitive frameworks as epistemic constraints
                          + Martingale breaking proof
                          + RAD metric + Sycophancy taxonomy (4 types)
                          [Đầu tiên address cả 4 gaps đồng thời]
```

---

## 10. Kế hoạch Thực hiện và Tài nguyên

### 10.1 Kế hoạch Theo Giai đoạn

**Giai đoạn 1 — Infrastructure và Pilot (Tháng 1–2)**

Triển khai full stack: Temporal.io, OpenHands, LiteLLM, Nemotron Nano 30B qua vLLM.

Implement 5 frameworks cốt lõi đại diện cho 3 nhóm: F01 (Critical Thinking), F07 (First Principles), F09 (Inversion), F10 (Bayesian), F12 (Devil's Advocate). Chạy pilot: 100 samples MATH-500 với 5 configs (T1 FULL, T4 ANTI_EDWS, T5 CORTEX_STYLE, T7 SPARSE_RANDOM, T8 FULLY_CONNECTED). Validate rằng RAD metric correlates với accuracy improvement trên pilot data.

**Go/no-go decision sau Giai đoạn 1:** Nếu EDWS không beat FULLY_CONNECTED trên pilot, cần rethink EDWS design trước khi invest vào full experiments. Nếu RAD không correlate với accuracy, cần rethink RAD definition.

**Giai đoạn 2 — Full Implementation (Tháng 3–4)**

Implement đủ 17 frameworks với OpenHands tool access. Phase-Specific Topology pipeline hoàn chỉnh (4 giai đoạn). EDWS computation. Temporal Memory Store với Redis cho temporal context. Thêm Nemotron v2 9B và 12B cho model ablation.

**Giai đoạn 3 — Full Experiments (Tháng 5–6)**

Chạy đầy đủ ablation matrix: 12 topology configs × 8 datasets × 4 model sizes × 3 seeds = 1,152 runs. Ưu tiên topology ablations (RQ1–RQ5). Sycophancy taxonomy validation với STI measurement. TempQuestions + FreshQA cho temporal context contribution.

**Giai đoạn 4 — Paper Writing (Tháng 7–8)**

Formal proof write-up cho martingale breaking. Draft full paper. Internal review và revision. arXiv preprint để establish priority. Submit NeurIPS 2026.

**Giai đoạn 5 — Journal Extension (Tháng 9–12)**

Human evaluation study (50+ domain experts). Domain-specific benchmarks (legal reasoning, medical diagnosis). Submit JAIR.

### 10.2 Tài nguyên Compute

| Resource | Specification |
|----------|--------------|
| Primary GPU | 4x H100 80GB hoặc 8x A100 80GB |
| Storage | ~100 TB (model outputs, reasoning traces, debate logs, checkpoints) |
| Estimated GPU-hours | ~350 giờ (pilot 50h + full ablation 300h) |
| Cloud cost estimate | $4,000–$6,000 nếu cần burst capacity ngoài local cluster |

### 10.3 Infrastructure Stack

| Component | Tool | Vai trò Research-Critical |
|-----------|------|--------------------------|
| Workflow orchestration | Temporal.io | Reproducibility guarantee, fault tolerance qua 1,152 runs |
| Agent execution | OpenHands | Grounded debate, sandboxed tool use |
| LLM routing | LiteLLM | Model swap by config, centralized logging |
| Model serving | vLLM | High-throughput inference cho 17 parallel agents |
| Temporal memory | Redis | Past debate sessions, temporal context |
| Experiment logging | PostgreSQL + W&B | LLM call logging, metric tracking |
| Observability | Prometheus + Grafana | GPU utilization, latency, failure rate |

### 10.4 Cấu trúc Paper Đề xuất

| Section | Nội dung | Độ dài ước tính |
|---------|---------|----------------|
| Abstract | Martingale barrier → 3 interventions → 5 contributions → key results | 200 từ |
| 1. Introduction | Problem framing, martingale, gap analysis, contributions | ~1 trang |
| 2. Related Work | MAD frameworks · Topology papers · Sycophancy · Test-time compute | ~1 trang |
| 3. Background | Martingale definition, Bayesian update model, Ensemble theory | ~0.5 trang |
| 4. EpiDebate | 17 Frameworks · 5 Layers · Phase-Specific Topology | ~2 trang |
| 5. Theory | Martingale breaking proof · RAD definition · EDWS justification | ~1.5 trang |
| 6. Experiments | Setup · Main results (RQ1–RQ7) · Topology ablation matrix | ~3 trang |
| 7. Analysis | RAD–Accuracy correlation · Sycophancy validation · Case studies | ~1 trang |
| 8. Conclusion | — | ~0.5 trang |
| Appendix | Framework prompts · Full ablation tables · Statistical tests · Reproducibility checklist | Không giới hạn |

---

## 11. Tài liệu Tham khảo

**MAD — Foundational:**

Du, Y., Li, S., Torralba, A., Tenenbaum, J., & Mordatch, I. (2023). Improving factuality and reasoning in language models through multi-agent debate. *ICML 2024*. arXiv:2305.14325.

Liang, T., He, Z., Jiao, W., et al. (2024). Encouraging divergent thinking in large language models through multi-agent debate. *EMNLP 2024*. arXiv:2305.19118.

Wang, J., Wang, J., Athiwaratkun, B., Zhang, C., & Zou, J. (2024). Mixture-of-agents enhances large language model capabilities. *ICLR 2025*. arXiv:2406.04692.

**MAD — Advanced:**

DMAD. (2025). Diverse multi-agent debate. *ICLR 2025*. OpenReview: t6QHYUOQL7.

Free-MAD. (2025). arXiv:2509.11035.

ReConcile. (2024). *ACL 2024*.

Ai, et al. (2025). Beyond majority voting: Bayesian-optimal aggregator for multi-agent debate. arXiv:2510.01499.

Yang, J., et al. (2025). Revisiting multi-agent debate as test-time scaling: A systematic study of conditional effectiveness. arXiv:2505.22960.

**Topology:**

Li, Y., Du, Y., Zhang, J., Hou, L., Grabowski, P., Li, Y., & Ie, E. (2024). Improving multi-agent debate with sparse communication topology. *EMNLP 2024 Findings*. arXiv:2406.11776.

Sun, Y., Zhao, Z., Wan, S., & Gong, C. (2025). CortexDebate: Debating sparsely and equally for multi-agent debate. *ACL 2025 Findings*. arXiv:2507.03928.

Zeng, X., et al. (2025). S²-MAD: Breaking the token barrier to enhance multi-agent debate efficiency. *NAACL 2025*. arXiv:2502.04790.

Topology Matters. (2026). Measuring memory leakage in multi-agent LLMs. arXiv:2512.04668.

**Martingale và Bayesian Update:**

NeurIPS 2025 Spotlight. The debate martingale. OpenReview: iUjGNJzrF1.

Choi, J., et al. (2025). Eliminating identity bias in multi-agent debate through anonymization. arXiv:2510.07517.

**Sycophancy:**

Sharma, M., Tong, M., Korbak, T., et al. (2023). Towards understanding sycophancy in language models. *ICLR 2024*. arXiv:2310.13548.

CONSENSAGENT. (2025). *ACL 2025 Findings*.

**Lý thuyết — Ensemble:**

Krogh, A., & Vedelsby, J. (1995). Neural network ensembles, cross validation, and active learning. *NeurIPS 1995*.

**Models:**

NVIDIA Technical Report. (2025). Nemotron-3 Nano 30B-A3B: Hybrid Mamba-Transformer MoE for efficient reasoning.

---

*EpiDebate Research Proposal v6.0 · Tháng 3, 2026*
