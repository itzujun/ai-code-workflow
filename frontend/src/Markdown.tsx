import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import './markdown.css';

/** 不渲染 HTML 和图片：内容来自 AI，外部图片可能泄露访问信息。 */
export function Markdown({ children }: { children: string }) {
  return (
    <div className="markdown">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        disallowedElements={['img']}
        components={{ a: ({ children: text, href }) => <a href={href} target="_blank" rel="noreferrer">{text}</a> }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}
