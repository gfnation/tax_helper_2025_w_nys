const params = new URLSearchParams(window.location.search);
const state = {
    householdId: params.get("hh") || "",
    taxYear: params.get("year") || "2025",
    docType: params.get("type") || "document",
    file: null,
};

document.getElementById("hh-id").textContent = state.householdId;
document.getElementById("year-id").textContent = state.taxYear;
if (state.docType) {
    document.getElementById("doc-type-eyebrow").textContent = state.docType.toUpperCase();
    document.getElementById("mobile-title").textContent = `Capture ${state.docType.toUpperCase()}`;
}

const cameraInput = document.getElementById("camera-input");
const captureBtn = document.getElementById("capture-btn");
const uploadBtn = document.getElementById("upload-btn");
const previewImg = document.getElementById("image-preview");
const statusEl = document.getElementById("status");

captureBtn.addEventListener("click", () => {
    cameraInput.click();
});

cameraInput.addEventListener("change", (e) => {
    if (e.target.files && e.target.files[0]) {
        state.file = e.target.files[0];
        const reader = new FileReader();
        reader.onload = (re) => {
            previewImg.src = re.target.result;
            previewImg.style.display = "block";
            uploadBtn.classList.remove("hidden");
            captureBtn.textContent = "🔄 Retake Photo";
        };
        reader.readAsDataURL(state.file);
    }
});

uploadBtn.addEventListener("click", async () => {
    if (!state.file || !state.householdId) return;

    statusEl.textContent = "Uploading...";
    statusEl.className = "subtle";
    uploadBtn.disabled = true;

    const formData = new FormData();
    formData.append("household_id", state.householdId);
    formData.append("tax_year", state.taxYear);
    formData.append("type_hint", state.docType);
    formData.append("files", state.file, `${state.docType}_mobile_${Date.now()}.jpg`);

    try {
        const resp = await fetch("/ingest", {
            method: "POST",
            body: formData,
        });
        const data = await resp.json();

        if (resp.ok) {
            statusEl.textContent = "✅ Uploaded! You can check your desktop.";
            statusEl.className = "ok";
            uploadBtn.classList.add("hidden");
            previewImg.style.display = "none";
            captureBtn.textContent = "📸 Take Another";
        } else {
            throw new Error(data.error || "Upload failed");
        }
    } catch (err) {
        statusEl.textContent = "❌ Error: " + err.message;
        statusEl.className = "err";
        uploadBtn.disabled = false;
    }
});
