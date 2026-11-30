package zhihuishu

import (
	"context"
	"fmt"
	"io"
	"time"
	"yatori-go-console/config"

	"github.com/yatori-dev/yatori-go-core/api/zhihuishu"
)

func StudyAssignments(ctx context.Context, setting config.Setting, user config.User, client *zhihuishu.Client, course zhihuishu.AICourse, output io.Writer) error {
	settings := user.CoursesCustom
	if settings.AutoExam != 1 && settings.AutoExam != 2 {
		return fmt.Errorf("智慧树章节作业需要 autoExam 为 1（AI）或 2（外部题库）")
	}
	if settings.AutoExam == 1 && setting.AiSetting.APIKEY == "" {
		return fmt.Errorf("智慧树章节作业需要配置 AI 密钥")
	}
	if settings.AutoExam == 2 && setting.ApiQueSetting.Url == "" {
		return fmt.Errorf("智慧树章节作业需要配置外部题库地址")
	}
	tasks, err := client.Assignments(ctx, course)
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "[智慧树] 待处理章节作业 %d 份。\n", len(tasks))
	completed := 0
	for _, task := range tasks {
		if task.Status == 6 || task.PeerReview || task.ExamTestID == "" {
			continue
		}
		if task.EndTime != "" {
			deadline, err := time.ParseInLocation("2006-01-02 15:04:05", task.EndTime, time.Local)
			if err == nil && time.Now().After(deadline) {
				fmt.Fprintf(output, "[智慧树] 作业“%s”已过截止时间，跳过。\n", safeText(task.Name))
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Fprintf(output, "[智慧树] 章节作业：%s\n", safeText(task.Name))
		paper, err := client.ClaimAssignment(ctx, course, task)
		if err != nil {
			return fmt.Errorf("作业“%s”领卷失败：%w", safeText(task.Name), err)
		}
		questions, err := client.AssignmentQuestions(ctx, course, paper)
		if err != nil {
			return fmt.Errorf("作业“%s”取题失败：%w", safeText(task.Name), err)
		}
		if len(questions) == 0 {
			fmt.Fprintln(output, "[智慧树] 该作业没有题目，跳过。")
			continue
		}
		answers := make([]string, len(questions))
		for i, question := range questions {
			if err := ctx.Err(); err != nil {
				return err
			}
			answers[i], err = masteryAnswer(setting, settings.AutoExam, question)
			if err != nil {
				return fmt.Errorf("作业“%s”第 %d 题获取答案失败，未提交：%w", safeText(task.Name), i+1, err)
			}
			fmt.Fprintf(output, "[智慧树] 已获取答案 %d/%d（%s）。\n", i+1, len(questions), safeText(question.TypeName))
		}
		for i, question := range questions {
			if err := client.SaveAssignmentAnswer(ctx, course, paper, question, answers[i]); err != nil {
				return fmt.Errorf("作业“%s”第 %d 题保存失败：%w", safeText(task.Name), i+1, err)
			}
		}
		if settings.ExamAutoSubmit == 0 {
			fmt.Fprintln(output, "[智慧树] 答案已保存，按 examAutoSubmit=0 保留待手动提交。")
			continue
		}
		result, err := client.SubmitAssignment(ctx, course, paper)
		if err != nil {
			return fmt.Errorf("作业“%s”提交失败：%w", safeText(task.Name), err)
		}
		completed++
		fmt.Fprintf(output, "[智慧树] 作业已提交（状态 %d）。\n", result.State)
	}
	fmt.Fprintf(output, "[智慧树] 本轮章节作业完成，已提交 %d 份。\n", completed)
	return nil
}
