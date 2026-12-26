package pdfnative

import (
	"context"
	"fmt"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// OutlineItem is a bookmark/outline entry. Page is a 0-based page index, or -1
// when the destination is unknown or not a page destination.
type OutlineItem struct {
	Title    string
	Page     int
	Children []OutlineItem
}

const (
	maxOutlineDepth = 64
	maxOutlineItems = 10000
)

// Outline returns the document's bookmark tree. Malformed bookmarks are
// skipped rather than failing the whole document; cycles are guarded against.
func (d *Document) Outline(ctx context.Context) (items []OutlineItem, err error) {
	defer func() {
		if r := recover(); r != nil {
			items = nil
			err = fmt.Errorf("pdfnative: panic reading outline: %v", r)
		}
	}()
	if d == nil {
		return nil, errDocumentClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := d.acquire(ctx); err != nil {
		return nil, err
	}
	defer d.worker.release()
	endOp := d.beginStreamOp(ctx)
	defer endOp()

	if d.pageCount == 0 {
		return nil, nil
	}
	inst := d.worker.inst
	visited := make(map[references.FPDF_BOOKMARK]struct{})
	total := 0

	var walk func(parent *references.FPDF_BOOKMARK, depth int) ([]OutlineItem, error)
	walk = func(parent *references.FPDF_BOOKMARK, depth int) ([]OutlineItem, error) {
		if depth > maxOutlineDepth || total >= maxOutlineItems {
			return nil, nil
		}
		firstResp, err := inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{
			Document: d.docRef,
			Bookmark: parent,
		})
		if err != nil {
			if d.reader != nil {
				if rerr := d.reader.lastError(); rerr != nil {
					return nil, fmt.Errorf("pdfnative: read outline: %w", rerr)
				}
			}
			return nil, fmt.Errorf("pdfnative: read outline: %w", err)
		}
		var out []OutlineItem
		cur := firstResp.Bookmark
		seenSiblings := make(map[references.FPDF_BOOKMARK]struct{})
		for cur != nil && total < maxOutlineItems {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			ref := *cur
			if _, ok := visited[ref]; ok {
				break
			}
			if _, ok := seenSiblings[ref]; ok {
				break
			}
			visited[ref] = struct{}{}
			seenSiblings[ref] = struct{}{}
			total++

			title := ""
			if titleResp, terr := inst.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: ref}); terr == nil {
				title = titleResp.Title
			}
			page := d.bookmarkPageLocked(ref)

			curRef := ref
			children, cerr := walk(&curRef, depth+1)
			if cerr != nil {
				return nil, cerr
			}
			out = append(out, OutlineItem{
				Title:    title,
				Page:     page,
				Children: children,
			})

			nextResp, nerr := inst.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{
				Document: d.docRef,
				Bookmark: ref,
			})
			if nerr != nil {
				break
			}
			cur = nextResp.Bookmark
		}
		return out, nil
	}
	items, err = walk(nil, 0)
	if err != nil {
		return nil, err
	}
	if serr := d.streamError(); serr != nil {
		return nil, serr
	}
	return items, nil
}

func (d *Document) bookmarkPageLocked(ref references.FPDF_BOOKMARK) int {
	inst := d.worker.inst
	page := -1
	if destResp, err := inst.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{
		Document: d.docRef,
		Bookmark: ref,
	}); err == nil && destResp.Dest != nil {
		if idxResp, err := inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{
			Document: d.docRef,
			Dest:     *destResp.Dest,
		}); err == nil {
			page = idxResp.Index
		}
	} else if actionResp, err := inst.FPDFBookmark_GetAction(&requests.FPDFBookmark_GetAction{
		Bookmark: ref,
	}); err == nil && actionResp.Action != nil {
		if destResp, err := inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{
			Document: d.docRef,
			Action:   *actionResp.Action,
		}); err == nil && destResp.Dest != nil {
			if idxResp, err := inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{
				Document: d.docRef,
				Dest:     *destResp.Dest,
			}); err == nil {
				page = idxResp.Index
			}
		}
	}
	if page < 0 || page >= d.pageCount {
		return -1
	}
	return page
}
