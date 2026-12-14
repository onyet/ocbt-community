import { useCallback, useEffect, useState, type FormEvent } from "react";
import { examApi } from "@/lib/exam-api";
import {
  type Master,
  type SchoolProfile,
  type QuestionBank,
  type QuestionItem,
  type ExamItem,
  createScheduleForm,
} from "@/components/exam/exam-types";

export function useExamPanel({
  section,
  canManageGlobalToken,
  activationOnly,
}: {
  section: "banks" | "schedule";
  canManageGlobalToken: boolean;
  activationOnly: boolean;
}) {
  const [banks, setBanks] = useState<QuestionBank[]>([]),
    [exams, setExams] = useState<ExamItem[]>([]),
    [classes, setClasses] = useState<Master[]>([]),
    [examRooms, setExamRooms] = useState<Master[]>([]),
    [examSessions, setExamSessions] = useState<Master[]>([]),
    [religions, setReligions] = useState<Master[]>([]);
  const [dialog, setDialog] = useState<"bank" | "question" | "schedule" | null>(
    null,
  );
  const [questionList, setQuestionList] = useState<QuestionItem[]>([]);
  const [questionBankTitle, setQuestionBankTitle] = useState("");
  const [editingQuestion, setEditingQuestion] = useState<number | null>(null);
  const [editingBank, setEditingBank] = useState<number | null>(null);
  const [editingExam, setEditingExam] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [globalToken, setGlobalToken] = useState("");
  const [globalTokenUpdatedAt, setGlobalTokenUpdatedAt] = useState("");
  const [bank, setBank] = useState({ code: "", title: "" });
  const [question, setQuestion] = useState({
    bankId: "",
    kind: "multiple-choice",
    prompt: "",
    weight: "1",
    a: "",
    b: "",
    c: "",
    d: "",
    e: "",
    correct: "A",
  });
  const [questionMedia, setQuestionMedia] = useState<
    { id: number; kind: string; mime: string }[]
  >([]);
  const [mediaBusy, setMediaBusy] = useState(false);
  const [scheduleDefaults, setScheduleDefaults] = useState({
    durationMinutes: "90",
    passingScore: "0",
    randomizeQuestions: true,
    randomizeOptions: false,
    rulesText: "",
  });
  const [schedule, setSchedule] = useState(() => createScheduleForm());
  const [schoolTimezone, setSchoolTimezone] = useState("");
  const [saving, setSaving] = useState(false);
  const [copyingBank, setCopyingBank] = useState<number | null>(null);
  const [notice, setNotice] = useState("");
  const [optionCount, setOptionCount] = useState(5);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [bankPreview, setBankPreview] = useState<{
    id: string;
    questions: QuestionItem[];
  } | null>(null);
  const [candyBank, setCandyBank] = useState<{
    id: number;
    title: string;
  } | null>(null);
  useEffect(() => {
    setBankPreview(null);
    if (!schedule.bankId || dialog !== "schedule") return;
    let active = true;
    void examApi
      .listQuestions(schedule.bankId)
      .then((questions) => {
        if (!active) return;
        setBankPreview({ id: schedule.bankId, questions });
        if (!editingExam)
          setSchedule((current) =>
            current.bankId === schedule.bankId &&
            current.objectiveQuestionCount === "0"
              ? {
                  ...current,
                  objectiveQuestionCount: String(
                    questions.filter((q) => q.kind === "multiple-choice")
                      .length,
                  ),
                }
              : current,
          );
      })
      .catch((e) => {
        if (active) setError((e as Error).message);
      });
    return () => {
      active = false;
    };
  }, [schedule.bankId, dialog, editingExam]);
  const matchesSearch = (code: string, title: string) =>
    `${code} ${title}`
      .toLocaleLowerCase("id-ID")
      .includes(search.toLocaleLowerCase("id-ID"));
  const visibleExams = exams.filter(
    (x) =>
      matchesSearch(x.code, x.title) &&
      (!statusFilter || x.status === statusFilter),
  );
  const visibleBanks = banks.filter((x) => matchesSearch(x.code, x.title));
  const load = useCallback(async () => {
    try {
      // Proctors (activationOnly) are not allowed to read banks; they only manage schedules.
      if (!activationOnly) setBanks(await examApi.listBanks());
      if (section === "schedule") {
        if (activationOnly) {
          setExams(await examApi.listExams());
        } else {
          const [e, c, r, ss, religionItems] = await Promise.all([
            examApi.listExams(),
            examApi.listMasters("class", true),
            examApi.listMasters("room", true),
            examApi.listMasters("school-session", true),
            examApi.listMasters("religion"),
          ]);
          setExams(e);
          setClasses(c);
          setExamRooms(r);
          setExamSessions(ss);
          setReligions(religionItems.filter((x) => x.active));
        }
      }
    } catch (e) {
      setError((e as Error).message);
    }
  }, [section, activationOnly]);
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    if (section !== "schedule" || activationOnly) return;
    void examApi
      .getSchool()
      .then((profile) => {
        setSchoolTimezone(profile.timezone || "");
        const nextDefaults = {
          durationMinutes: String(profile.defaultDurationMinutes ?? 90),
          passingScore: String(profile.defaultPassingScore ?? 0),
          randomizeQuestions: profile.defaultRandomizeQuestions ?? true,
          randomizeOptions: profile.defaultRandomizeOptions ?? false,
          rulesText: profile.examRulesText ?? "",
        };
        setScheduleDefaults(nextDefaults);
        setSchedule((current) =>
          current.code || current.title || current.bankId
            ? current
            : createScheduleForm(nextDefaults),
        );
      })
      .catch(() => setSchoolTimezone(""));
  }, [section, activationOnly]);
  useEffect(() => {
    if (!canManageGlobalToken || section !== "schedule") return;
    void examApi
      .getGlobalToken()
      .then((item) => {
        setGlobalToken(item.token);
        setGlobalTokenUpdatedAt(item.updatedAt || "");
      })
      .catch((e) => setError(e.message));
  }, [canManageGlobalToken, section]);
  async function copyBank(x: QuestionBank) {
    const code = window.prompt("Kode bank salinan", `${x.code}-SALIN`);
    if (!code) return;
    const title = window.prompt("Judul bank salinan", `${x.title} (salinan)`);
    if (!title) return;
    setError("");
    setCopyingBank(x.id);
    try {
      await examApi.copyBank(x.id, code, title);
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setCopyingBank(null);
    }
  }
  async function saveGlobalToken(rotate = false) {
    setError("");
    try {
      const item = rotate
        ? await examApi.rotateGlobalToken()
        : await examApi.setGlobalToken(globalToken);
      setGlobalToken(item.token);
      setGlobalTokenUpdatedAt(item.updatedAt || "");
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function addBank(e: FormEvent) {
    e.preventDefault();
    setError("");
    try {
      await examApi.saveBank(editingBank, bank);
      setBank({ code: "", title: "" });
      setEditingBank(null);
      setDialog(null);
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function addQuestion(e: FormEvent) {
    e.preventDefault();
    setError("");
    const options =
      question.kind === "multiple-choice"
        ? [
            {
              label: "A",
              content: question.a,
              correct: question.correct === "A",
            },
            {
              label: "B",
              content: question.b,
              correct: question.correct === "B",
            },
            {
              label: "C",
              content: question.c,
              correct: question.correct === "C",
            },
            {
              label: "D",
              content: question.d,
              correct: question.correct === "D",
            },
            {
              label: "E",
              content: question.e,
              correct: question.correct === "E",
            },
          ].slice(0, optionCount)
        : [];
    try {
      await examApi.saveQuestion(editingQuestion, question.bankId, {
        kind: question.kind,
        prompt: question.prompt,
        weight: Number(question.weight),
        options,
      });
      setQuestion({
        ...question,
        prompt: "",
        a: "",
        b: "",
        c: "",
        d: "",
        e: "",
      });
      setEditingQuestion(null);
      setDialog(null);
      await load();
      if (questionBankTitle) {
        const bankItem = banks.find((x) => x.title === questionBankTitle);
        if (bankItem) setQuestionList(await examApi.listQuestions(bankItem.id));
      }
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function showQuestions(x: QuestionBank) {
    setError("");
    try {
      setQuestionList(await examApi.listQuestions(x.id));
      setQuestionBankTitle(x.title);
    } catch (e) {
      setError((e as Error).message);
    }
  }
  function editQuestion(x: QuestionItem) {
    const options = Object.fromEntries(
      x.options.map((o) => [o.label.toLowerCase(), o.content]),
    );
    const correct = x.options.find((o) => o.correct)?.label || "A";
    setQuestion({
      bankId: String(x.bankId),
      kind: x.kind,
      prompt: x.prompt,
      weight: String(x.weight),
      a: String(options.a || ""),
      b: String(options.b || ""),
      c: String(options.c || ""),
      d: String(options.d || ""),
      e: String(options.e || ""),
      correct,
    });
    setOptionCount(x.kind === "multiple-choice" ? x.options.length : 5);
    setEditingQuestion(x.id);
    setQuestionMedia([]);
    setDialog("question");
  }
  async function uploadQuestionMedia(file?: File) {
    if (!file || !editingQuestion || !question.bankId) return;
    setMediaBusy(true);
    setError("");
    try {
      const rec = await examApi.uploadQuestionMedia(
        question.bankId,
        editingQuestion,
        file,
      );
      setQuestionMedia((current) => [...current, rec]);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setMediaBusy(false);
    }
  }
  async function deleteQuestionMedia(id: number) {
    setMediaBusy(true);
    setError("");
    try {
      await examApi.deleteMedia(id);
      setQuestionMedia((current) => current.filter((item) => item.id !== id));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setMediaBusy(false);
    }
  }
  async function deleteQuestion(x: QuestionItem) {
    if (!window.confirm(`Hapus soal nomor ${x.position}?`)) return;
    try {
      await examApi.deleteQuestion(x.id);
      setQuestionList(questionList.filter((item) => item.id !== x.id));
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function duplicateQuestion(x: QuestionItem) {
    try {
      await examApi.duplicateQuestion(x.id);
      const bankItem = banks.find((item) => item.title === questionBankTitle);
      if (bankItem) setQuestionList(await examApi.listQuestions(bankItem.id));
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  async function addExam(e: FormEvent) {
    e.preventDefault();
    if (saving) return;
    setError("");
    setNotice("");
    if (schedule.classIds.length === 0) {
      setError("Pilih minimal satu kelas untuk jadwal ujian.");
      return;
    }
    const startTime = new Date(schedule.startsAt).getTime();
    const endTime = new Date(schedule.endsAt).getTime();
    if (
      !Number.isFinite(startTime) ||
      !Number.isFinite(endTime) ||
      endTime - startTime < Number(schedule.durationMinutes) * 60000
    ) {
      setError(
        "Waktu selesai harus sesudah waktu mulai dan cukup untuk durasi ujian.",
      );
      return;
    }
    setSaving(true);
    try {
      await examApi.saveExam(editingExam, {
        ...schedule,
        bankId: Number(schedule.bankId),
        durationMinutes: Number(schedule.durationMinutes),
        startsAt: new Date(schedule.startsAt).toISOString(),
        endsAt: new Date(schedule.endsAt).toISOString(),
        classIds: schedule.classIds.map(Number),
        roomIds: schedule.roomIds.map(Number),
        schoolSessionIds: schedule.schoolSessionIds.map(Number),
        passingScore: Number(schedule.passingScore),
        objectiveQuestionCount: Number(schedule.objectiveQuestionCount),
        objectiveWeightPercent: Number(schedule.objectiveWeightPercent),
        essayWeightPercent: Number(schedule.essayWeightPercent),
        displayObjectiveCount: Number(schedule.displayObjectiveCount),
        displayEssayCount: Number(schedule.displayEssayCount),
        rulesText: schedule.rulesText,
      });
      setSchedule(createScheduleForm(scheduleDefaults));
      setNotice(
        editingExam
          ? "Perubahan jadwal disimpan."
          : "Jadwal disimpan sebagai draf. Periksa kembali, lalu aktifkan ujian saat siap.",
      );
      setEditingExam(null);
      setDialog(null);
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  }
  async function publish(id: number) {
    if (
      !window.confirm(
        "Aktifkan ujian ini? Soal dan pengaturan jadwal akan dikunci. Peserta dapat mulai sesuai waktu yang ditentukan.",
      )
    )
      return;
    setError("");
    try {
      await examApi.publishExam(id);
      await load();
    } catch (e) {
      setError((e as Error).message);
    }
  }
  return {
    banks,
    exams,
    classes,
    examRooms,
    examSessions,
    religions,
    dialog,
    setDialog,
    questionList,
    questionBankTitle,
    editingQuestion,
    setEditingQuestion,
    editingBank,
    setEditingBank,
    editingExam,
    setEditingExam,
    error,
    setError,
    globalToken,
    setGlobalToken,
    globalTokenUpdatedAt,
    bank,
    setBank,
    question,
    setQuestion,
    questionMedia,
    setQuestionMedia,
    mediaBusy,
    scheduleDefaults,
    schedule,
    setSchedule,
    schoolTimezone,
    saving,
    copyingBank,
    notice,
    setNotice,
    optionCount,
    setOptionCount,
    search,
    setSearch,
    statusFilter,
    setStatusFilter,
    bankPreview,
    candyBank,
    setCandyBank,
    copyBank,
    saveGlobalToken,
    addBank,
    addQuestion,
    showQuestions,
    editQuestion,
    uploadQuestionMedia,
    deleteQuestionMedia,
    deleteQuestion,
    duplicateQuestion,
    addExam,
    publish,
    visibleExams,
    visibleBanks,
    load,
    section,
    canManageGlobalToken,
    activationOnly,
  };
}

export type ExamPanelState = ReturnType<typeof useExamPanel>;
