export function matchesFeedbackScope(
  feedback: { attemptId: string; dueOccurrenceId?: string | null },
  dueOccurrenceId?: string,
  attemptId?: string,
): boolean {
  return (attemptId === undefined || feedback.attemptId === attemptId)
    && (feedback.dueOccurrenceId ?? undefined) === dueOccurrenceId;
}
